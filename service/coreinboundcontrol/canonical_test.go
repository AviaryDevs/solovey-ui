package coreinboundcontrol

import (
	"reflect"
	"testing"
)

func TestExactStringsPreservesCanonicalSnapshotValues(t *testing.T) {
	input := []string{"udp", "tcp", "udp", "tcp"}
	if got := exactStrings(input); !reflect.DeepEqual(got, []string{"tcp", "udp"}) {
		t.Fatalf("canonical strings: %#v", got)
	}
	if !reflect.DeepEqual(input, []string{"udp", "tcp", "udp", "tcp"}) {
		t.Fatalf("caller input changed: %#v", input)
	}
	if empty := exactStrings(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("empty snapshot values must encode as an array: %#v", empty)
	}
}
