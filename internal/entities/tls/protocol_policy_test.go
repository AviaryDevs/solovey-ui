package entitytls

import (
	"encoding/json"
	"testing"
)

func TestProtocolValidatorEnforcesInstalledPanelTLSPolicy(t *testing.T) {
	for _, tc := range []struct{ field, value, code string }{
		{"engine", `"windows"`, "TLS_ENGINE_UNAVAILABLE"},
		{"spoof", `"fixture"`, "TLS_SPOOF_UNAVAILABLE"},
		{"spoof_method", `"fixture"`, "TLS_SPOOF_UNAVAILABLE"},
	} {
		validator := ProtocolValidator()
		tls := `{"enabled":true,"` + tc.field + `":` + tc.value + `}`
		findings := validator.StoredOutboundFindings("naive", "outbound.options", json.RawMessage(`{"tls":`+tls+`}`))
		if len(findings) == 0 || findings[0].Code != tc.code || findings[0].Path != "outbound.options.tls."+tc.field {
			t.Fatalf("stored Naive admission: %#v", findings)
		}
		findings = validator.ConfigFindings([]byte(`{"outbounds":[{"type":"naive","tls":` + tls + `}]}`))
		if len(findings) == 0 || findings[0].Code != tc.code || findings[0].Path != "outbounds[0].tls."+tc.field {
			t.Fatalf("resolved Naive admission: %#v", findings)
		}
	}
}
