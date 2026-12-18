package entityinbounds

import (
	"encoding/json"

	"github.com/AviaryDevs/solovey-runtime/config/compatibility"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
)

type OptionsUpgrade = compatibility.InboundOptionsUpgrade

func PrepareOptionsUpgrade(kind, path string, source json.RawMessage) (OptionsUpgrade, error) {
	return compatibility.PrepareInboundOptionsUpgrade(kind, path, source)
}

func CompatibilityCatalogue() []diagnostics.CompatibilityFact {
	return compatibility.InboundCompatibilityCatalogue()
}

func TUNDNSFindings(config []byte) []diagnostics.Finding {
	return compatibility.TUNDNSFindings(config)
}
