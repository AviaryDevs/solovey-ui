package capabilities

import (
	"reflect"
	"testing"
)

func TestCapturedDNSObservationIsRequiredAndIndependent(t *testing.T) {
	environment := Environment{InterfacesAvailable: true, Interfaces: []Interface{{Name: "b", Eligible: true}, {Name: "a", Eligible: true}, {Name: "a", Eligible: true}, {Name: "loopback"}}}
	snapshot := CurrentWithEnvironment(environment)
	if !reflect.DeepEqual(snapshot.MulticastInterfaces, []string{"a", "b"}) {
		t.Fatal("interface projection is not deterministic")
	}
	fact := snapshot.Resolve("dns", "mdns")
	*fact.RuntimeEligible = false
	if !snapshot.Resolve("dns", "mdns").Available {
		t.Fatal("resolved copy mutated captured snapshot")
	}
	for i := range snapshot.Facts {
		if snapshot.Facts[i].Category == "dns" && snapshot.Facts[i].Type == "mdns" {
			snapshot.Facts[i].RuntimeEligible = nil
		}
	}
	if snapshot.Resolve("dns", "mdns").Available {
		t.Fatal("missing dependency capture authorized multicast")
	}
}
