package resourceinventory

import (
	"context"
	"fmt"
	"time"

	corefacts "github.com/AviaryDevs/solovey-runtime/core/resourceinventory"
	hostresources "github.com/AviaryDevs/solovey-ui/componenthost/resources"
	"github.com/AviaryDevs/solovey-ui/service/coreinboundcontrol"
	"gorm.io/gorm"
)

type CoreInboundTransportProviderV2 struct {
	db      *gorm.DB
	control *coreinboundcontrol.Service
}

func NewCoreInboundTransportProviderV2(db *gorm.DB, control *coreinboundcontrol.Service) *CoreInboundTransportProviderV2 {
	return &CoreInboundTransportProviderV2{db: db, control: control}
}
func (*CoreInboundTransportProviderV2) ProviderID() string { return "core-sing-box-inbounds-v2" }

func (p *CoreInboundTransportProviderV2) InboundTransportCapabilitiesV2(ctx context.Context, now time.Time) ([]hostresources.InboundTransportCapabilityV2, error) {
	if p == nil || p.db == nil {
		return nil, fmt.Errorf("inbound transport database is unavailable")
	}
	if p.control == nil {
		return nil, fmt.Errorf("inbound transport control is unavailable")
	}
	snapshots, err := p.control.ListSnapshots(ctx, hostresources.MaxInboundTransportFactsV2+1)
	if err != nil {
		return nil, err
	}
	if len(snapshots) > hostresources.MaxInboundTransportFactsV2 {
		return nil, fmt.Errorf("inbound transport cardinality exceeded")
	}
	identity := p.control.Identity(ctx)
	quic := coreinboundcontrol.ReadQUICBuildFeatureV1(identity)
	result := make([]hostresources.InboundTransportCapabilityV2, 0, len(snapshots))
	for _, snapshot := range snapshots {
		result = append(result, corefacts.ProjectInboundTransportV2(snapshot, identity, quic, now))
	}
	return result, nil
}
