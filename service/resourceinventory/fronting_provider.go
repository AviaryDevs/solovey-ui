package resourceinventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	corefacts "github.com/AviaryDevs/solovey-runtime/core/resourceinventory"
	hostresources "github.com/AviaryDevs/solovey-ui/componenthost/resources"
	"github.com/AviaryDevs/solovey-ui/service/coreinboundcontrol"
	"gorm.io/gorm"
)

const coreFrontingBackendProviderIDV1 = "core"

type CoreFrontingBackendProviderV1 struct {
	db        *gorm.DB
	now       func() time.Time
	snapshots func(context.Context, int) ([]coreinboundcontrol.InboundFallbackSnapshotV1, error)
}

func NewCoreFrontingBackendProviderV1(db *gorm.DB, control *coreinboundcontrol.Service) *CoreFrontingBackendProviderV1 {
	provider := &CoreFrontingBackendProviderV1{db: db, now: time.Now}
	if control != nil {
		provider.snapshots = control.ListSnapshots
	}
	return provider
}

func (p *CoreFrontingBackendProviderV1) ProviderID() string { return coreFrontingBackendProviderIDV1 }

func (p *CoreFrontingBackendProviderV1) FrontingBackendFactsV1(ctx context.Context, now time.Time) ([]hostresources.FrontingBackendFactV1, error) {
	values, err := p.frontingFacts(ctx, now)
	if err != nil {
		return nil, err
	}
	result := make([]hostresources.FrontingBackendFactV1, 0, len(values))
	for _, value := range values {
		result = append(result, value.Fact)
	}
	return result, nil
}

func (p *CoreFrontingBackendProviderV1) frontingFacts(ctx context.Context, now time.Time) ([]corefacts.BoundFact[hostresources.FrontingBackendFactV1], error) {
	if p == nil || p.db == nil {
		return nil, errors.New("core_fronting_backend_provider_unavailable")
	}
	if p.snapshots == nil {
		return nil, errors.New("core_fronting_backend_control_unavailable")
	}
	now = now.UTC()
	if now.IsZero() {
		now = p.currentTime()
	}
	snapshots, err := p.snapshots(ctx, hostresources.MaxResourceFacts+1)
	if err != nil || len(snapshots) > hostresources.MaxResourceFacts {
		return nil, errors.New("core_fronting_backend_inventory_unavailable")
	}
	return corefacts.ProjectFronting(snapshots, expectedApplicationOwner(), now), nil
}

func (p *CoreFrontingBackendProviderV1) AcquireEndpointLease(ctx context.Context, request hostresources.AcquireEndpointLeaseRequestV1) (hostresources.EndpointLeaseV1, error) {
	if request.Validate() != nil {
		return hostresources.EndpointLeaseV1{}, errors.New("endpoint_lease_acquire_request_v1_invalid")
	}
	now := p.currentTime()
	facts, err := p.frontingFacts(ctx, now)
	if err != nil {
		return hostresources.EndpointLeaseV1{}, err
	}
	inboundID, proposed, proposalErr := corefacts.ProposeFrontingLease(facts, request, now)
	if inboundID == 0 {
		return hostresources.EndpointLeaseV1{}, proposalErr
	}
	var result hostresources.EndpointLeaseV1
	err = p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []model.InboundEndpointLease
		if queryErr := tx.Where("provider_id = ? AND resource_id = ? AND endpoint_id = ? AND state <> ?", p.ProviderID(), request.ExactReference.ResourceID,
			request.ExactReference.EndpointID, string(hostresources.EndpointLeaseReleased)).Find(&rows).Error; queryErr != nil {
			return queryErr
		}
		if len(rows) > 1 {
			return hostresources.ErrEndpointLeaseConflictV1
		}
		if len(rows) == 1 {
			current, decodeErr := decodeCoreEndpointLeaseV1(rows[0])
			if decodeErr != nil {
				return decodeErr
			}
			if current.LeaseID == proposed.LeaseID && current.HolderID == request.HolderID && current.ExactReference == request.ExactReference && current.ExpiresAt > now.Unix() {
				result = current
				return nil
			}
			return hostresources.ErrEndpointLeaseConflictV1
		}
		result = proposed
		if proposalErr != nil {
			return proposalErr
		}
		row, rowErr := encodeCoreEndpointLeaseV1(result, inboundID, request.RequestID)
		if rowErr != nil {
			return rowErr
		}
		return tx.Create(&row).Error
	})
	return result, err
}

func (p *CoreFrontingBackendProviderV1) FenceEndpointLease(ctx context.Context, request hostresources.MutateEndpointLeaseRequestV1) (hostresources.EndpointLeaseV1, error) {
	return p.mutateEndpointLease(ctx, request, hostresources.EndpointLeaseFence)
}

func (p *CoreFrontingBackendProviderV1) ActivateEndpointLease(ctx context.Context, request hostresources.MutateEndpointLeaseRequestV1) (hostresources.EndpointLeaseV1, error) {
	return p.mutateEndpointLease(ctx, request, hostresources.EndpointLeaseActivate)
}

func (p *CoreFrontingBackendProviderV1) mutateEndpointLease(ctx context.Context, request hostresources.MutateEndpointLeaseRequestV1, mutation hostresources.EndpointLeaseMutation) (hostresources.EndpointLeaseV1, error) {
	if request.Validate(false) != nil {
		return hostresources.EndpointLeaseV1{}, errors.New("endpoint_lease_mutation_request_v1_invalid")
	}
	now := p.currentTime()
	var result hostresources.EndpointLeaseV1
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, current, err := loadCoreEndpointLeaseV1(tx, request.LeaseID)
		if err != nil {
			return err
		}
		if row.LastRequestID == request.RequestID {
			result = current
			return nil
		}
		if current.LeaseRevision != request.ExpectedRevision {
			return hostresources.ErrEndpointLeaseConflictV1
		}
		next, err := corefacts.AdvanceFrontingLease(current, hostresources.EndpointLeaseCASV1{
			RequestID: request.RequestID, LeaseID: request.LeaseID, ExpectedRevision: request.ExpectedRevision,
		}, mutation, now)
		if err != nil {
			return err
		}
		encoded, err := encodeCoreEndpointLeaseV1(next, row.InboundID, request.RequestID)
		if err != nil {
			return err
		}
		update := tx.Model(&model.InboundEndpointLease{}).Where("lease_id = ? AND lease_revision = ?", row.LeaseID, current.LeaseRevision).Updates(encoded)
		if update.Error != nil || update.RowsAffected != 1 {
			return hostresources.ErrEndpointLeaseConflictV1
		}
		result = next
		return nil
	})
	return result, err
}

func (p *CoreFrontingBackendProviderV1) ReleaseEndpointLease(ctx context.Context, request hostresources.ReleaseEndpointLeaseRequestV1) (hostresources.EndpointLeaseV1, error) {
	if request.Validate() != nil {
		return hostresources.EndpointLeaseV1{}, errors.New("endpoint_lease_release_request_v1_invalid")
	}
	now := p.currentTime()
	var result hostresources.EndpointLeaseV1
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, current, err := loadCoreEndpointLeaseV1(tx, request.LeaseID)
		if err != nil {
			return err
		}
		if row.LastRequestID == request.RequestID {
			result = current
			return nil
		}
		if current.LeaseRevision != request.ExpectedRevision {
			return hostresources.ErrEndpointLeaseConflictV1
		}
		next, err := corefacts.AdvanceFrontingLease(current, hostresources.EndpointLeaseCASV1{
			RequestID: request.RequestID, LeaseID: request.LeaseID, ExpectedRevision: request.ExpectedRevision,
		}, hostresources.EndpointLeaseRelease, now)
		if err != nil {
			return err
		}
		encoded, err := encodeCoreEndpointLeaseV1(next, row.InboundID, request.RequestID)
		if err != nil {
			return err
		}
		update := tx.Model(&model.InboundEndpointLease{}).Where("lease_id = ? AND lease_revision = ?", row.LeaseID, current.LeaseRevision).Updates(encoded)
		if update.Error != nil || update.RowsAffected != 1 {
			return hostresources.ErrEndpointLeaseConflictV1
		}
		result = next
		return nil
	})
	return result, err
}

func (p *CoreFrontingBackendProviderV1) GetEndpointLease(ctx context.Context, request hostresources.GetEndpointLeaseRequestV1) (hostresources.EndpointLeaseV1, error) {
	if request.Validate() != nil {
		return hostresources.EndpointLeaseV1{}, errors.New("endpoint_lease_get_request_v1_invalid")
	}
	_, lease, err := loadCoreEndpointLeaseV1(p.db.WithContext(ctx), request.LeaseID)
	return lease, err
}

func (p *CoreFrontingBackendProviderV1) ListEndpointLeases(ctx context.Context, request hostresources.ListEndpointLeasesRequestV1) ([]hostresources.EndpointLeaseV1, error) {
	if request.Validate() != nil {
		return nil, errors.New("endpoint_lease_list_request_v1_invalid")
	}
	var rows []model.InboundEndpointLease
	if err := p.db.WithContext(ctx).Where("provider_id = ? AND holder_id = ?", p.ProviderID(), request.HolderID).Order("lease_id ASC").Limit(int(request.Limit)).Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]hostresources.EndpointLeaseV1, 0, len(rows))
	for _, row := range rows {
		lease, err := decodeCoreEndpointLeaseV1(row)
		if err != nil {
			return nil, err
		}
		result = append(result, lease)
	}
	return result, nil
}

func (p *CoreFrontingBackendProviderV1) currentTime() time.Time {
	if p != nil && p.now != nil {
		return p.now().UTC()
	}
	return time.Now().UTC()
}

func loadCoreEndpointLeaseV1(db *gorm.DB, leaseID string) (model.InboundEndpointLease, hostresources.EndpointLeaseV1, error) {
	var row model.InboundEndpointLease
	if err := db.Where("lease_id = ?", leaseID).First(&row).Error; err != nil {
		return row, hostresources.EndpointLeaseV1{}, err
	}
	lease, err := decodeCoreEndpointLeaseV1(row)
	return row, lease, err
}

func decodeCoreEndpointLeaseV1(row model.InboundEndpointLease) (hostresources.EndpointLeaseV1, error) {
	var lease hostresources.EndpointLeaseV1
	var reference hostresources.FrontingBackendReferenceV1
	if json.Unmarshal(row.LeaseJSON, &lease) != nil || json.Unmarshal(row.ExactReferenceJSON, &reference) != nil || lease.Validate() != nil ||
		lease.ExactReference != reference || row.LeaseID != lease.LeaseID || row.ProviderID != lease.AuthorityProviderID || row.HolderID != lease.HolderID ||
		row.ResourceID != lease.ExactReference.ResourceID || row.EndpointID != lease.ExactReference.EndpointID || row.LeaseRevision != lease.LeaseRevision ||
		row.State != string(lease.State) || row.IssuedAtUnix != lease.IssuedAt || row.RenewedAtUnix != lease.RenewedAt || row.ExpiresAtUnix != lease.ExpiresAt ||
		row.ReleasedAtUnix != lease.ReleasedAt {
		return hostresources.EndpointLeaseV1{}, errors.New("endpoint_lease_authority_v1_invalid")
	}
	return lease, nil
}

func encodeCoreEndpointLeaseV1(lease hostresources.EndpointLeaseV1, inboundID uint, requestID string) (model.InboundEndpointLease, error) {
	if inboundID == 0 || lease.Validate() != nil || requestID == "" {
		return model.InboundEndpointLease{}, errors.New("endpoint_lease_authority_v1_invalid")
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
		ExactReferenceJSON: referenceJSON, LeaseJSON: leaseJSON, LeaseRevision: lease.LeaseRevision, State: string(lease.State), LastRequestID: requestID,
		IssuedAtUnix: lease.IssuedAt, RenewedAtUnix: lease.RenewedAt, ExpiresAtUnix: lease.ExpiresAt, ReleasedAtUnix: lease.ReleasedAt,
	}, nil
}

func (p *CoreFrontingBackendProviderV1) String() string {
	return fmt.Sprintf("%s-fronting-backend-provider", p.ProviderID())
}

var _ hostresources.FrontingBackendProviderV1 = (*CoreFrontingBackendProviderV1)(nil)
