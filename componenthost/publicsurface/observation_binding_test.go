package publicsurface

import (
	"testing"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/publicsurface"
)

func TestPublicObservationBindingUsesCanonicalSubscription(t *testing.T) {
	before := canonical.ObservationSubscribers()
	sub, unsubscribe, err := SubscribeObservations(1)
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribe()
	if got := ObservationSubscribers(); got != before+1 || canonical.ObservationSubscribers() != got {
		t.Fatalf("Panel and Host disagree on registered subscribers: %d", got)
	}
	want := canonical.Observation{ResourceID: "public-web:test", ResourceKind: "public_site", PathClass: "fallback_path"}
	canonical.EmitObservation(want)
	select {
	case got := <-sub.Observations():
		if got != want {
			t.Fatalf("classified observation changed: %#v", got)
		}
	default:
		t.Fatal("Panel subscribed outside the canonical registry")
	}
	unsubscribe()
	EmitObservation(want)
	if sub.Pending() != 0 || canonical.ObservationSubscribers() != before {
		t.Fatal("unsubscribe did not remove the Panel subscription from future emissions")
	}
}
