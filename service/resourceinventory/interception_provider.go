package resourceinventory

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	corefacts "github.com/AviaryDevs/solovey-runtime/core/resourceinventory"
	hostsurface "github.com/AviaryDevs/solovey-ui/componenthost/hostsurface"
	hostresources "github.com/AviaryDevs/solovey-ui/componenthost/resources"
	"github.com/AviaryDevs/solovey-ui/service/coreinboundcontrol"
	"gorm.io/gorm"
)

const coreInterceptionProviderIDV1 = "core"

type CoreInterceptionProviderV1 struct {
	db        *gorm.DB
	now       func() time.Time
	snapshots func(context.Context, int) ([]coreinboundcontrol.InboundFallbackSnapshotV1, error)
	surfaces  func() hostsurface.Snapshot
}

func NewCoreInterceptionProviderV1(db *gorm.DB, control *coreinboundcontrol.Service) *CoreInterceptionProviderV1 {
	provider := &CoreInterceptionProviderV1{
		db: db, now: time.Now, surfaces: hostsurface.CurrentSnapshot,
	}
	if control != nil {
		provider.snapshots = control.ListSnapshots
	}
	return provider
}

func (*CoreInterceptionProviderV1) ProviderID() string { return coreInterceptionProviderIDV1 }

func (p *CoreInterceptionProviderV1) InterceptionFactsV1(ctx context.Context, now time.Time) ([]hostresources.InterceptionInboundFactV1, error) {
	values, err := p.interceptionFacts(ctx, now)
	if err != nil {
		return nil, err
	}
	result := make([]hostresources.InterceptionInboundFactV1, 0, len(values))
	for _, value := range values {
		result = append(result, value.Fact)
	}
	return result, nil
}

func (p *CoreInterceptionProviderV1) interceptionFacts(ctx context.Context, now time.Time) ([]corefacts.BoundFact[hostresources.InterceptionInboundFactV1], error) {
	if p == nil || p.db == nil || p.snapshots == nil {
		return nil, errors.New("core_interception_provider_unavailable")
	}
	now = now.UTC()
	if now.IsZero() {
		now = p.currentTime()
	}
	snapshots, err := p.snapshots(ctx, hostresources.MaxResourceFacts+1)
	if err != nil || len(snapshots) > hostresources.MaxResourceFacts {
		return nil, errors.New("core_interception_inventory_unavailable")
	}
	surfaceSnapshot := hostsurface.Snapshot{}
	if p.surfaces != nil {
		surfaceSnapshot = p.surfaces()
	}
	return corefacts.ProjectInterception(snapshots, surfaceSnapshot, expectedApplicationOwner(), now), nil
}

func (p *CoreInterceptionProviderV1) AcquireInterceptionLease(ctx context.Context, request hostresources.AcquireInterceptionLeaseRequestV1) (hostresources.InterceptionLeaseV1, error) {
	if request.Validate() != nil {
		return hostresources.InterceptionLeaseV1{}, errors.New("interception_lease_acquire_request_v1_invalid")
	}
	now := p.currentTime()
	facts, err := p.interceptionFacts(ctx, now)
	if err != nil {
		return hostresources.InterceptionLeaseV1{}, err
	}
	inboundID, proposed, proposalErr := corefacts.ProposeInterceptionLease(facts, request, now)
	if inboundID == 0 {
		return hostresources.InterceptionLeaseV1{}, proposalErr
	}
	var result hostresources.InterceptionLeaseV1
	err = p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []model.InboundEndpointLease
		if queryErr := tx.Where("provider_id = ? AND resource_id = ? AND endpoint_id = ? AND state <> ?",
			p.ProviderID(), request.ExactReference.ResourceID, request.ExactReference.EndpointID,
			string(hostresources.EndpointLeaseReleased)).Find(&rows).Error; queryErr != nil {
			return queryErr
		}
		if len(rows) > 1 {
			return hostresources.ErrInterceptionLeaseConflictV1
		}
		if len(rows) == 1 {
			current, decodeErr := decodeCoreInterceptionLeaseV1(rows[0])
			if decodeErr == nil && current.LeaseID == proposed.LeaseID && current.HolderID == request.HolderID &&
				current.ExactReference.CanonicalReferenceRevision == request.ExactReference.CanonicalReferenceRevision &&
				current.ExpiresAt > now.Unix() {
				result = current
				return nil
			}
			return hostresources.ErrInterceptionLeaseConflictV1
		}
		result = proposed
		if proposalErr != nil {
			return proposalErr
		}
		row, encodeErr := encodeCoreInterceptionLeaseV1(result, inboundID, request.RequestID)
		if encodeErr != nil {
			return encodeErr
		}
		return tx.Create(&row).Error
	})
	return result, err
}

func (p *CoreInterceptionProviderV1) FenceInterceptionLease(ctx context.Context, request hostresources.MutateInterceptionLeaseRequestV1) (hostresources.InterceptionLeaseV1, error) {
	return p.mutateInterceptionLease(ctx, request, hostresources.EndpointLeaseFence)
}

func (p *CoreInterceptionProviderV1) ActivateInterceptionLease(ctx context.Context, request hostresources.MutateInterceptionLeaseRequestV1) (hostresources.InterceptionLeaseV1, error) {
	return p.mutateInterceptionLease(ctx, request, hostresources.EndpointLeaseActivate)
}

func (p *CoreInterceptionProviderV1) RenewInterceptionLease(ctx context.Context, request hostresources.MutateInterceptionLeaseRequestV1) (hostresources.InterceptionLeaseV1, error) {
	return p.mutateInterceptionLease(ctx, request, hostresources.EndpointLeaseRenew)
}

func (p *CoreInterceptionProviderV1) mutateInterceptionLease(ctx context.Context, request hostresources.MutateInterceptionLeaseRequestV1, mutation hostresources.EndpointLeaseMutation) (hostresources.InterceptionLeaseV1, error) {
	if request.Validate(mutation == hostresources.EndpointLeaseRenew) != nil {
		return hostresources.InterceptionLeaseV1{}, errors.New("interception_lease_mutation_request_v1_invalid")
	}
	now := p.currentTime()
	var result hostresources.InterceptionLeaseV1
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, current, err := loadCoreInterceptionLeaseV1(tx, request.LeaseID)
		if err != nil {
			return err
		}
		if row.LastRequestID == request.RequestID {
			result = current
			return nil
		}
		if current.LeaseRevision != request.ExpectedRevision {
			return hostresources.ErrInterceptionLeaseConflictV1
		}
		next, err := corefacts.AdvanceInterceptionLease(current, request.ExpectedRevision, mutation, request.FreshnessSeconds, now)
		if err != nil {
			return err
		}
		encoded, err := encodeCoreInterceptionLeaseV1(next, row.InboundID, request.RequestID)
		if err != nil {
			return err
		}
		update := tx.Model(&model.InboundEndpointLease{}).
			Where("lease_id = ? AND lease_revision = ?", row.LeaseID, current.LeaseRevision).Updates(encoded)
		if update.Error != nil || update.RowsAffected != 1 {
			return hostresources.ErrInterceptionLeaseConflictV1
		}
		result = next
		return nil
	})
	return result, err
}

func (p *CoreInterceptionProviderV1) ReleaseInterceptionLease(ctx context.Context, request hostresources.ReleaseInterceptionLeaseRequestV1) (hostresources.InterceptionLeaseV1, error) {
	if request.Validate() != nil {
		return hostresources.InterceptionLeaseV1{}, errors.New("interception_lease_release_request_v1_invalid")
	}
	now := p.currentTime()
	var result hostresources.InterceptionLeaseV1
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, current, err := loadCoreInterceptionLeaseV1(tx, request.LeaseID)
		if err != nil {
			return err
		}
		if row.LastRequestID == request.RequestID {
			result = current
			return nil
		}
		if current.LeaseRevision != request.ExpectedRevision {
			return hostresources.ErrInterceptionLeaseConflictV1
		}
		next, err := corefacts.AdvanceInterceptionLease(current, request.ExpectedRevision, hostresources.EndpointLeaseRelease, 0, now)
		if err != nil {
			return err
		}
		encoded, err := encodeCoreInterceptionLeaseV1(next, row.InboundID, request.RequestID)
		if err != nil {
			return err
		}
		update := tx.Model(&model.InboundEndpointLease{}).
			Where("lease_id = ? AND lease_revision = ?", row.LeaseID, current.LeaseRevision).Updates(encoded)
		if update.Error != nil || update.RowsAffected != 1 {
			return hostresources.ErrInterceptionLeaseConflictV1
		}
		result = next
		return nil
	})
	return result, err
}

func (p *CoreInterceptionProviderV1) GetInterceptionLease(ctx context.Context, request hostresources.GetInterceptionLeaseRequestV1) (hostresources.InterceptionLeaseV1, error) {
	if request.Validate() != nil {
		return hostresources.InterceptionLeaseV1{}, errors.New("interception_lease_get_request_v1_invalid")
	}
	_, result, err := loadCoreInterceptionLeaseV1(p.db.WithContext(ctx), request.LeaseID)
	return result, err
}

func (p *CoreInterceptionProviderV1) ListInterceptionLeases(ctx context.Context, request hostresources.ListInterceptionLeasesRequestV1) ([]hostresources.InterceptionLeaseV1, error) {
	if request.Validate() != nil {
		return nil, errors.New("interception_lease_list_request_v1_invalid")
	}
	var rows []model.InboundEndpointLease
	if err := p.db.WithContext(ctx).Where("provider_id = ? AND holder_id = ? AND lease_id LIKE ?",
		p.ProviderID(), request.HolderID, "core-interception-%").Order("lease_id ASC").Limit(int(request.Limit)).Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]hostresources.InterceptionLeaseV1, 0, len(rows))
	for _, row := range rows {
		lease, err := decodeCoreInterceptionLeaseV1(row)
		if err != nil {
			return nil, err
		}
		result = append(result, lease)
	}
	return result, nil
}

func (p *CoreInterceptionProviderV1) currentTime() time.Time {
	if p != nil && p.now != nil {
		return p.now().UTC()
	}
	return time.Now().UTC()
}

func loadCoreInterceptionLeaseV1(db *gorm.DB, leaseID string) (model.InboundEndpointLease, hostresources.InterceptionLeaseV1, error) {
	var row model.InboundEndpointLease
	if err := db.Where("lease_id = ?", leaseID).First(&row).Error; err != nil {
		return row, hostresources.InterceptionLeaseV1{}, err
	}
	lease, err := decodeCoreInterceptionLeaseV1(row)
	return row, lease, err
}

func decodeCoreInterceptionLeaseV1(row model.InboundEndpointLease) (hostresources.InterceptionLeaseV1, error) {
	var lease hostresources.InterceptionLeaseV1
	var reference hostresources.InterceptionReferenceV1
	if json.Unmarshal(row.LeaseJSON, &lease) != nil || json.Unmarshal(row.ExactReferenceJSON, &reference) != nil ||
		lease.Validate() != nil || lease.ExactReference.CanonicalReferenceRevision != reference.CanonicalReferenceRevision ||
		row.LeaseID != lease.LeaseID || row.ProviderID != lease.AuthorityProviderID || row.HolderID != lease.HolderID ||
		row.ResourceID != lease.ExactReference.ResourceID || row.EndpointID != lease.ExactReference.EndpointID ||
		row.LeaseRevision != lease.LeaseRevision || row.State != string(lease.State) ||
		row.IssuedAtUnix != lease.IssuedAt || row.RenewedAtUnix != lease.RenewedAt ||
		row.ExpiresAtUnix != lease.ExpiresAt || row.ReleasedAtUnix != lease.ReleasedAt {
		return hostresources.InterceptionLeaseV1{}, errors.New("interception_lease_authority_v1_invalid")
	}
	return lease, nil
}

func encodeCoreInterceptionLeaseV1(lease hostresources.InterceptionLeaseV1, inboundID uint, requestID string) (model.InboundEndpointLease, error) {
	if inboundID == 0 || lease.Validate() != nil || strings.TrimSpace(requestID) == "" {
		return model.InboundEndpointLease{}, errors.New("interception_lease_authority_v1_invalid")
	}
	referenceJSON, err := json.Marshal(lease.ExactReference)
	if err != nil {
		return model.InboundEndpointLease{}, err
	}
	leaseJSON, err := json.Marshal(lease)
	if err != nil {
		return model.InboundEndpointLease{}, err
	}
	return model.InboundEndpointLease{
		LeaseID: lease.LeaseID, InboundID: inboundID, ProviderID: lease.AuthorityProviderID, HolderID: lease.HolderID,
		ResourceID: lease.ExactReference.ResourceID, EndpointID: lease.ExactReference.EndpointID,
		ExactReferenceJSON: referenceJSON, LeaseJSON: leaseJSON, LeaseRevision: lease.LeaseRevision,
		State: string(lease.State), LastRequestID: requestID, IssuedAtUnix: lease.IssuedAt,
		RenewedAtUnix: lease.RenewedAt, ExpiresAtUnix: lease.ExpiresAt, ReleasedAtUnix: lease.ReleasedAt,
	}, nil
}

var _ hostresources.InterceptionProviderV1 = (*CoreInterceptionProviderV1)(nil)
