package coreinboundcontrol

import "github.com/AviaryDevs/solovey-runtime/core/inboundcapability"

// ResolveNativeFallbackCapabilityV1 binds the common provider shape rules to
// Panel's exact runtime/build provenance. The persisted qualification identity
// is unchanged by this behavior-preserving relocation.
func ResolveNativeFallbackCapabilityV1(input CapabilityInputV1) NativeFallbackCapabilityV1 {
	result := inboundcapability.ResolveNativeFallbackCapabilityV1(input, RuntimeIdentityVerifiedV1)
	result.CapabilityResolverRevision = CapabilityResolverRevisionV1
	return result
}

func safeALPN(value string) bool { return inboundcapability.ALPNNameValidV1(value) }
