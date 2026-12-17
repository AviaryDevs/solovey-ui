package fallbacktargets_test

import (
	"testing"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/fallbacktargets"
	panel "github.com/AviaryDevs/solovey-ui/componenthost/fallbacktargets"
)

func TestPanelUsesHostFallbackRegistryInstance(t *testing.T) {
	if panel.Default != canonical.Default {
		t.Fatal("Panel activated a second Fallback registry")
	}
}
