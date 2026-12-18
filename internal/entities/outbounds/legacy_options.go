package outbounds

import (
	"encoding/json"

	"github.com/AviaryDevs/solovey-runtime/config/compatibility"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
)

func PrepareOptionsUpgrade(kind, path string, source json.RawMessage) (json.RawMessage, []diagnostics.Finding, error) {
	return compatibility.PrepareOutboundOptionsUpgrade(kind, path, source)
}

func CompatibilityCatalogue() []diagnostics.CompatibilityFact {
	return compatibility.OutboundCompatibilityCatalogue()
}
