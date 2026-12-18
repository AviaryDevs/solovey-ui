// Package management binds the shared endpoint and recovery evidence owner to
// the Panel's resource inventory and installed composition.
package management

import (
	"context"
	"strings"
	"time"

	"github.com/AviaryDevs/solovey-host/componenthost/managementevidence"
	hostfacts "github.com/AviaryDevs/solovey-ui/componenthost/hostsurface"
	hostresources "github.com/AviaryDevs/solovey-ui/componenthost/resources"
)

var evidence = managementevidence.NewEvidenceRegistry()

func RegisterEvidenceProvider(provider managementevidence.EvidenceProvider) (func(), error) {
	return evidence.Register(provider)
}

func RecoveryEvidence(ctx context.Context, now time.Time) managementevidence.EvidenceSnapshot {
	return evidence.Snapshot(ctx, now)
}

func CurrentEndpoints(ctx context.Context, now time.Time) []hostresources.ManagementEndpointV1 {
	resources := hostresources.Snapshot(ctx)
	return Endpoints(resources.Resources, hostfacts.CurrentSnapshot(), now)
}

func Endpoints(resources []hostresources.ProtectableResource, surfaces hostfacts.Snapshot, now time.Time) []hostresources.ManagementEndpointV1 {
	return managementevidence.Endpoints(resources, surfaces, now, applicationKind)
}

func applicationKind(resourceKind string) (hostresources.ManagementServiceKind, bool) {
	switch strings.ToLower(strings.TrimSpace(resourceKind)) {
	case "panel_web":
		return hostresources.ManagementPanel, true
	case "subscription":
		return hostresources.ManagementSubscriptionAdmin, true
	default:
		return "", false
	}
}
