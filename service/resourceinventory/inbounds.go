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

type inboundContributor struct {
	db      *gorm.DB
	control *coreinboundcontrol.Service
}

func (inboundContributor) Owner() string { return "core" }

func (c inboundContributor) ListProtectableResources(ctx context.Context) ([]hostresources.ProtectableResource, error) {
	if c.db == nil {
		return nil, fmt.Errorf("inbound database is unavailable")
	}
	if c.control == nil {
		return nil, fmt.Errorf("inbound control is unavailable")
	}
	snapshots, err := c.control.ListSnapshots(ctx, hostresources.MaxResourceFacts+1)
	if err != nil {
		return nil, err
	}
	owner := expectedApplicationOwner()
	result := make([]hostresources.ProtectableResource, 0, len(snapshots))
	for _, snapshot := range snapshots {
		result = append(result, corefacts.ProjectInbound(snapshot, owner, time.Now()))
	}
	return result, nil
}
