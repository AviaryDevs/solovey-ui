package hostsurface_test

import (
	"context"
	"sync/atomic"
	"testing"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/hostsurface"
	panel "github.com/AviaryDevs/solovey-ui/componenthost/hostsurface"
)

type registryFixture struct{ calls atomic.Int32 }

func (*registryFixture) SourceID() string { return "fixture-panel-host-registry" }
func (f *registryFixture) Observe(context.Context, canonical.Limits) (canonical.Observation, error) {
	f.calls.Add(1)
	return canonical.Observation{}, nil
}

func TestPanelHostSurfaceUsesHostRegistryWithoutObservingOnRegister(t *testing.T) {
	if panel.Default != canonical.Default {
		t.Fatal("Panel maintains an independent Host Surface registry")
	}
	fixture := &registryFixture{}
	unregister, err := canonical.Register(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer unregister()
	if duplicate, err := panel.Register(fixture); err == nil {
		duplicate()
		t.Fatal("Panel registration did not see the direct Host claim")
	}
	_ = panel.CurrentSnapshot()
	if fixture.calls.Load() != 0 {
		t.Fatal("registration or a snapshot read executed an observation")
	}
	panel.Reconcile(t.Context())
	if got := fixture.calls.Load(); got != 1 {
		t.Fatalf("Panel fetched %d observations, want 1", got)
	}
	unregister()
	panel.Reconcile(t.Context())
	if fixture.calls.Load() != 1 {
		t.Fatal("removed registration remained active")
	}
}
