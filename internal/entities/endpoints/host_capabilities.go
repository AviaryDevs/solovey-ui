package endpoints

import (
	"encoding/json"

	"github.com/AviaryDevs/solovey-runtime/config/compatibility"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
)

func HostCapabilityFindings(kind, path string, source json.RawMessage) []diagnostics.Finding {
	return compatibility.HostCapabilityFindings(kind, path, source)
}
