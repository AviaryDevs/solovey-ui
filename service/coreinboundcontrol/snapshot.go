package coreinboundcontrol

import (
	"context"
	"slices"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/core/inboundshape"
)

type EffectiveInboundReader = inboundshape.EffectiveInboundReader
type ExactEffectiveInboundReader = inboundshape.ExactEffectiveInboundReader

func buildSnapshot(inbound model.Inbound, tlsReferenceCount int64, identity CoreRuntimeIdentityV1, effectiveReader EffectiveInboundReader, principalCounts ...int) InboundFallbackSnapshotV1 {
	principalCount := 0
	if len(principalCounts) != 0 && principalCounts[0] > 0 {
		principalCount = principalCounts[0]
	}
	expectedRuntimeDigest := ""
	if content, err := inbound.MarshalJSON(); err == nil {
		expectedRuntimeDigest, _ = inboundshape.DigestConfigured(context.Background(), content)
	}
	return buildSnapshotWithRuntimeDigest(inbound, tlsReferenceCount, identity, effectiveReader, principalCount, expectedRuntimeDigest)
}

// Bind the Panel-owned row, hydrated effective digest and trusted build evidence
// to the common provider observation without exposing storage to the Runtime.
func buildSnapshotWithRuntimeDigest(inbound model.Inbound, tlsReferenceCount int64, identity CoreRuntimeIdentityV1, reader EffectiveInboundReader, principalCount int, expectedRuntimeDigest string) InboundFallbackSnapshotV1 {
	configured, _ := inbound.MarshalJSON()
	source := inboundshape.Source{ID: inbound.Id, Tag: inbound.Tag, Type: inbound.Type, Options: inbound.Options, Configured: configured,
		TLSID: inbound.TlsId, TLSReferenceCount: tlsReferenceCount, PrincipalCount: principalCount, ExpectedRuntimeDigest: expectedRuntimeDigest}
	if inbound.Tls != nil {
		source.TLS = &inboundshape.TLSRecord{ID: inbound.Tls.Id, Server: inbound.Tls.Server}
	}
	return inboundshape.Inspect(source, identity, reader, inboundshape.CapabilityPolicy{ResolverRevision: CapabilityResolverRevisionV1, RequireTLSReference: true, Verify: RuntimeIdentityVerifiedV1})
}

func containsReason(values []ReasonCode, target ReasonCode) bool {
	return slices.Contains(values, target)
}
