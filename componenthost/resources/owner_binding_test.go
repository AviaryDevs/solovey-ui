package resources_test

import (
	"context"
	"slices"
	"testing"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/resources"
	panel "github.com/AviaryDevs/solovey-ui/componenthost/resources"
)

type bindingContributor struct{}

func (bindingContributor) Owner() string { return "owner-binding" }
func (bindingContributor) ListProtectableResources(context.Context) ([]canonical.ProtectableResource, error) {
	return []canonical.ProtectableResource{{
		ID: "owner-binding:listener", Kind: "listener", Protocol: "tcp", Port: 8443,
		Listen: "127.0.0.1", Source: "fixture",
	}}, nil
}

func TestPanelUsesHostResourceRegistryInstances(t *testing.T) {
	if panel.Default != canonical.Default || panel.DefaultFrontingBackendsV1 != canonical.DefaultFrontingBackendsV1 ||
		panel.DefaultLocalProxiesV1 != canonical.DefaultLocalProxiesV1 || panel.DefaultInboundTransportsV2 != canonical.DefaultInboundTransportsV2 ||
		panel.DefaultInterceptionsV1 != canonical.DefaultInterceptionsV1 || panel.DefaultIngressScopesV1 != canonical.DefaultIngressScopesV1 {
		t.Fatal("Panel activated a second resource registry")
	}
	stop, err := panel.Register(bindingContributor{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	contains := func(snapshot canonical.ResourceSnapshot) bool {
		return slices.ContainsFunc(snapshot.Resources, func(resource canonical.ProtectableResource) bool {
			return resource.ID == "owner-binding:listener" && resource.Owner == "owner-binding"
		})
	}
	if !contains(canonical.Refresh(t.Context())) {
		t.Fatal("Panel registration is missing from Host inventory")
	}
	stop()
	if contains(panel.Snapshot(t.Context())) {
		t.Fatal("Panel retained a stale inventory after stopping its registration")
	}
}
