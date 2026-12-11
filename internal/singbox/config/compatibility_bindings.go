package singboxconfig

import (
	"encoding/json"

	"github.com/AviaryDevs/solovey-runtime/config/compatibility"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	capabilities "github.com/AviaryDevs/solovey-ui/internal/entities/capabilities"
)

func managedRuSmartRuleSet() compatibility.ManagedRuleSet {
	return compatibility.ManagedRuleSet{
		Tag: managedRuSmartRuleSetTag, StoredPath: managedRuSmartRuleSetRelativePath, RuntimePath: managedRuSmartRuleSetPath(),
	}
}

func PrepareHTTPUpgrade(config []byte) (compatibility.HTTPCompatibility, error) {
	return compatibility.PrepareHTTPUpgrade(config, managedRuSmartRuleSet())
}

func PrepareHTTPDownloads(config []byte) (compatibility.HTTPCompatibility, error) {
	return compatibility.PrepareHTTPDownloads(config, managedRuSmartRuleSet())
}

func ValidateHTTPConfig(config []byte) ([]diagnostics.Finding, error) {
	return compatibility.ValidateHTTPConfig(config, managedRuSmartRuleSet())
}

func DNSRuntimeFindings(config []byte, environment capabilities.Environment) []diagnostics.Finding {
	fact := func(category, kind string) compatibility.DNSCapability {
		outcome := capabilities.ResolveWithEnvironment(category, kind, environment)
		return compatibility.DNSCapability{Available: outcome.Available, Reason: outcome.Reason}
	}
	return compatibility.DNSRuntimeFindings(config, compatibility.DNSRuntimeEnvironment{
		MDNS: fact("dns", "mdns"), ResolvedDNS: fact("dns", "resolved"),
		ResolvedService: fact("services", "resolved"), MulticastInterfaces: environment.MulticastNames(),
	})
}

func CurrentDNSRuntimeFindings(config []byte) []diagnostics.Finding {
	if compatibility.HasSelectedDNSTransport(config) {
		return DNSRuntimeFindings(config, capabilities.ObserveEnvironment())
	}
	return nil
}

func readRawString(object map[string]json.RawMessage, key string) string {
	var value string
	_ = json.Unmarshal(object[key], &value)
	return value
}
