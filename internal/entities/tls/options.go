package entitytls

import (
	"encoding/json"

	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	"github.com/AviaryDevs/solovey-runtime/config/protocol"
	"github.com/AviaryDevs/solovey-runtime/config/tlschecks"
)

func ProtocolValidator() protocol.Validator {
	return protocol.Validator{AdmitTLS: PanelTLSAdmission}
}

func TLSOptionsFindings(side, path string, source json.RawMessage) []diagnostics.Finding {
	return tlschecks.TLSOptionsFindings(side, path, source, PanelTLSAdmission)
}

func TLSConfigFindings(source []byte) []diagnostics.Finding {
	return tlschecks.TLSConfigFindings(source, PanelTLSAdmission)
}

func NaiveOutboundTLSFindings(path string, source json.RawMessage) []diagnostics.Finding {
	return tlschecks.NaiveOutboundTLSFindings(path, source, PanelTLSAdmission)
}

func PanelTLSAdmission(path string, engine, spoof, spoofMethod json.RawMessage) []diagnostics.Finding {
	var findings []diagnostics.Finding
	if engine != nil {
		var decoded string
		if json.Unmarshal(engine, &decoded) != nil || decoded != "" && decoded != "go" {
			findings = append(findings, tlschecks.NewFinding(path+".engine", "TLS_ENGINE_UNAVAILABLE", diagnostics.Error, "Only the product's Go TLS engine is authorized."))
		}
	}
	for _, field := range []struct {
		name  string
		value json.RawMessage
	}{{"spoof", spoof}, {"spoof_method", spoofMethod}} {
		if tlschecks.HasOptionValue(field.value) {
			findings = append(findings, tlschecks.NewFinding(path+"."+field.name, "TLS_SPOOF_UNAVAILABLE", diagnostics.Error, "Privileged TLS spoof activation has no product/deployment authorization."))
		}
	}
	return findings
}
