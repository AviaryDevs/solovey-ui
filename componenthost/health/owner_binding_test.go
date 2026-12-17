package health_test

import (
	"context"
	"sync/atomic"
	"testing"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/health"
	panel "github.com/AviaryDevs/solovey-ui/componenthost/health"
)

type registryFixture struct{ calls atomic.Int32 }

func (*registryFixture) ResourceID() string { return "fixture:panel:host-registry" }
func (f *registryFixture) Check(context.Context) panel.Result {
	f.calls.Add(1)
	return panel.Result{Status: panel.StatusOK, Check: "fixture", FactCode: "fixture_ok"}
}

func TestPanelHealthUsesHostRegistryWithoutObservingOnRegister(t *testing.T) {
	if panel.Default != canonical.Default {
		t.Fatal("Panel maintains an independent Health registry")
	}
	fixture := &registryFixture{}
	unregister, err := panel.Register(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer unregister()
	if fixture.calls.Load() != 0 {
		t.Fatal("registration executed a Health check")
	}
	if duplicate, err := canonical.Register(fixture); err == nil {
		duplicate()
		t.Fatal("direct Host registration did not see the Panel claim")
	}
	got := canonical.Check(t.Context(), fixture.ResourceID())
	if got.Status != canonical.StatusOK || fixture.calls.Load() != 1 {
		t.Fatalf("canonical Health check did not use the Panel registration: %+v", got)
	}
	unregister()
	if got := panel.Check(t.Context(), fixture.ResourceID()); got.Status != panel.StatusMissingCapability {
		t.Fatalf("removed registration remains visible: %+v", got)
	}
}

func TestPanelProbeRegistriesAreCanonicalHostInstances(t *testing.T) {
	if panel.DefaultProtocolProbesV1 != canonical.DefaultProtocolProbesV1 ||
		panel.DefaultLocalProxyProbesV1 != canonical.DefaultLocalProxyProbesV1 ||
		panel.DefaultInterceptionProbesV1 != canonical.DefaultInterceptionProbesV1 {
		t.Fatal("Panel maintains an independent probe registry")
	}
	if count := panel.DefaultInterceptionProbesV1.ProviderCount(); count != 0 {
		t.Fatalf("import registered %d interception probes without composition", count)
	}
}
