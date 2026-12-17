package coreinboundcontrol

import "testing"

func TestRuntimeFallbackShapeUsesPanelQualification(t *testing.T) {
	input := CapabilityInputV1{
		Runtime: exactIdentity(true), ShapeKnown: true, InboundType: "trojan",
		Listener: ListenerShapeV1{Network: "tcp", Port: 443}, TLS: TLSShapeV1{Enabled: true},
		DefaultFallback: TargetShapeV1{Present: true, Kind: "tcp_host_port"},
	}
	got := ResolveNativeFallbackCapabilityV1(input)
	if got.Disposition != CapabilitySupported || got.CapabilityResolverRevision != CapabilityResolverRevisionV1 {
		t.Fatalf("verified Panel identity lost its Runtime fallback: %+v", got)
	}
	input.Runtime.SingBoxModuleSum = "h1:drift"
	got = ResolveNativeFallbackCapabilityV1(input)
	if got.Disposition != CapabilityUnknown || !containsReason(got.ReasonCodes, ReasonRuntimeIdentityUnverified) {
		t.Fatalf("unqualified identity received Runtime fallback support: %+v", got)
	}
}
