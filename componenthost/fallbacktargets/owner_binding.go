// Package fallbacktargets preserves the Panel import path for the Host registry.
package fallbacktargets

import canonical "github.com/AviaryDevs/solovey-host/componenthost/fallbacktargets"

const (
	TargetSchemaV1     = canonical.TargetSchemaV1
	LeaseSchemaV1      = canonical.LeaseSchemaV1
	MaxReferenceLeases = canonical.MaxReferenceLeases
	ReadinessReady     = canonical.ReadinessReady
	ReadinessNotReady  = canonical.ReadinessNotReady
	ReadinessStale     = canonical.ReadinessStale
	ReadinessUnknown   = canonical.ReadinessUnknown
)

type (
	Readiness              = canonical.Readiness
	TargetIdentity         = canonical.TargetIdentity
	EndpointCapability     = canonical.EndpointCapability
	TargetV1               = canonical.TargetV1
	TargetReferenceV1      = canonical.TargetReferenceV1
	ReferenceLeaseV1       = canonical.ReferenceLeaseV1
	Provider               = canonical.Provider
	Snapshot               = canonical.Snapshot
	Registry               = canonical.Registry
	LeaseStore             = canonical.LeaseStore
	LeaseManager           = canonical.LeaseManager
	MemoryStore            = canonical.MemoryStore
	RegistrySnapshotV2     = canonical.RegistrySnapshotV2
	RegistryReservationsV2 = canonical.RegistryReservationsV2
)

var Default = canonical.Default

func NewRegistry() *Registry { return canonical.NewRegistry() }

func NewMemoryStore() *MemoryStore { return canonical.NewMemoryStore() }
