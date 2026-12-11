package singboxconfig

import (
	"encoding/json"
	"runtime"
	"testing"

	"github.com/AviaryDevs/solovey-runtime/config/compatibility"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	capabilities "github.com/AviaryDevs/solovey-ui/internal/entities/capabilities"
)

func TestCoreEditorIncludesDNSActionsAndTUNModes(t *testing.T) {
	contract := EditorContract()
	if len(contract.DNSActions["evaluate"]) == 0 || len(contract.TUNDNSModes) != 3 {
		t.Fatal("pinned editor contract missing")
	}
}

func TestDNSRuntimeChecksEverySelectedInterfaceAndBusOwner(t *testing.T) {
	environment := capabilities.Environment{InterfacesAvailable: true, Interfaces: []capabilities.Interface{{Name: "good", Eligible: true}, {Name: "bad"}}, SystemBusAvailable: true, Resolve1Name: capabilities.Resolve1NameUnclaimed}
	for _, interfaces := range []any{nil, "good", []string{"good"}} {
		source, _ := json.Marshal(map[string]any{"dns": map[string]any{"servers": []any{map[string]any{"type": "mdns", "interface": interfaces}}}})
		if findings := DNSRuntimeFindings(source, environment); len(findings) != 0 {
			t.Fatalf("valid interfaces: %+v", findings)
		}
	}
	if !hasDNSCode(DNSRuntimeFindings([]byte(`{"dns":{"servers":[{"type":"mdns","interface":["good","bad"]}]}}`), environment), "dns_mdns_interface_unavailable") {
		t.Fatal("partly unusable explicit selection accepted")
	}
	if !hasDNSCode(DNSRuntimeFindings([]byte(`{"dns":{"servers":[{"type":"mdns","interface":"bad"}]}}`), environment), "dns_mdns_interface_unavailable") {
		t.Fatal("unusable scalar interface accepted")
	}
	source := []byte(`{"dns":{"servers":[{"type":"resolved","service":"resolver"}]},"services":[{"type":"resolved","tag":"resolver"}]}`)
	if findings := DNSRuntimeFindings(source, environment); runtime.GOOS == "linux" && len(findings) != 0 || runtime.GOOS != "linux" && len(findings) == 0 {
		t.Fatalf("platform facts: %+v", findings)
	}
	environment.Resolve1Name = capabilities.Resolve1NameOtherProcess
	if len(DNSRuntimeFindings(source, environment)) == 0 {
		t.Fatal("other resolve1 owner authorized")
	}
	if findings := compatibility.DNSSelectedTransportFindings(source); len(findings) != 0 {
		t.Fatal("host environment contaminated portable validation")
	}
}

func hasDNSCode(findings []diagnostics.Finding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}
