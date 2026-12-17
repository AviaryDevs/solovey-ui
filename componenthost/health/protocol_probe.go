package health

import canonical "github.com/AviaryDevs/solovey-host/componenthost/health"

const ProtocolProbeCapabilitySchemaV1 = canonical.ProtocolProbeCapabilitySchemaV1
const ProtocolProbeObservationSchemaV1 = canonical.ProtocolProbeObservationSchemaV1
const MaxProtocolProbeDuration = canonical.MaxProtocolProbeDuration
const MaxProtocolProbeFreshness = canonical.MaxProtocolProbeFreshness
const MaxProtocolProbeProvidersV1 = canonical.MaxProtocolProbeProvidersV1

type ProtocolProbeTargetV1 = canonical.ProtocolProbeTargetV1
type ProtocolProbeCapabilityV1 = canonical.ProtocolProbeCapabilityV1
type ProtocolProbeRequestV1 = canonical.ProtocolProbeRequestV1
type ProtocolProbeObservationV1 = canonical.ProtocolProbeObservationV1
type ProtocolProbeProviderV1 = canonical.ProtocolProbeProviderV1
type ProtocolProbeRegistryV1 = canonical.ProtocolProbeRegistryV1

func NewProtocolProbeRegistryV1() *ProtocolProbeRegistryV1 {
	return canonical.NewProtocolProbeRegistryV1()
}

var DefaultProtocolProbesV1 = canonical.DefaultProtocolProbesV1

func FinalizeProtocolProbeCapabilityV1(value ProtocolProbeCapabilityV1) ProtocolProbeCapabilityV1 {
	return canonical.FinalizeProtocolProbeCapabilityV1(value)
}

func FinalizeProtocolProbeObservationV1(value ProtocolProbeObservationV1) ProtocolProbeObservationV1 {
	return canonical.FinalizeProtocolProbeObservationV1(value)
}
