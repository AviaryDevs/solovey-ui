package management

import (
	"strings"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-host/componenthost/hostsurface"
	"github.com/AviaryDevs/solovey-host/componenthost/resources"
)

func TestPanelBindsOnlyItsManagementResourceKinds(t *testing.T) {
	now := time.Unix(10_000, 0).UTC()
	var inventory []resources.ProtectableResource
	want := map[uint16]resources.ManagementServiceKind{2053: resources.ManagementPanel, 2054: resources.ManagementSubscriptionAdmin}
	for i, name := range []string{"panel_web", "subscription", "ordinary"} {
		inventory = append(inventory, resources.ProtectableResource{ID: "core:" + name, Kind: name, Owner: "panel", Protocol: "tcp", Listen: "127.0.0.1", Port: 2053 + i,
			Capabilities: resources.ProtectableResourceCapabilities{ConfigRevision: strings.Repeat("a", 64), OwnerRevision: strings.Repeat("b", 64)}})
	}
	got := Endpoints(inventory, hostsurface.Snapshot{}, now)
	if len(got) != len(want) {
		t.Fatalf("management endpoints: %#v", got)
	}
	for _, endpoint := range got {
		if want[endpoint.Port] != endpoint.ServiceKind || !endpoint.ConfiguredIntent || endpoint.ObservedListener {
			t.Fatalf("incorrect Panel management intent: %#v", endpoint)
		}
		delete(want, endpoint.Port)
	}
}
