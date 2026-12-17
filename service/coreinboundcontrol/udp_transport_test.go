package coreinboundcontrol

import (
	"reflect"
	"testing"
)

type exactEffectiveReader struct{ typ, tag, digest string }

func (f exactEffectiveReader) LookupInbound(string) (bool, string, string, bool) {
	return true, f.typ, f.tag, true
}
func (f exactEffectiveReader) LookupInboundExact(string) (bool, string, string, string, uint64, bool) {
	digest := f.digest
	if digest == "" {
		digest = strings64("a")
	}
	return true, f.typ, f.tag, digest, 7, true
}
func strings64(value string) string {
	result := ""
	for len(result) < 64 {
		result += value
	}
	return result[:64]
}

func TestQUICBuildAttestationIsDeterministicAndPinned(t *testing.T) {
	identity := exactIdentity(true)
	left := ReadQUICBuildFeatureV1(identity)
	right := ReadQUICBuildFeatureV1(identity)
	if left.Revision == "" || !reflect.DeepEqual(left, right) || left.SourceRevision != PinnedSingBoxSourceRevision || left.ModuleRevision == "" {
		t.Fatalf("features differ: %#v %#v", left, right)
	}
	unknown := ReadQUICBuildFeatureV1(ResolveRuntimeIdentityV1(RuntimeBuildInputV1{}))
	if unknown.State != BuildFeatureUnknown {
		t.Fatalf("unknown runtime yielded %s", unknown.State)
	}
}
