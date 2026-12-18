package singboxconfig

import (
	"encoding/json"

	"github.com/AviaryDevs/solovey-runtime/config/compatibility"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	capabilities "github.com/AviaryDevs/solovey-ui/internal/entities/capabilities"
)

func ManagedRuleSet() compatibility.ManagedRuleSet {
	return compatibility.ManagedRuleSet{
		Tag: managedRuSmartRuleSetTag, StoredPath: managedRuSmartRuleSetRelativePath, RuntimePath: managedRuSmartRuleSetPath(),
	}
}

func PrepareHTTPUpgrade(config []byte) (compatibility.HTTPCompatibility, error) {
	return compatibility.PrepareHTTPUpgrade(config, ManagedRuleSet())
}

func PrepareHTTPDownloads(config []byte) (compatibility.HTTPCompatibility, error) {
	return compatibility.PrepareHTTPDownloads(config, ManagedRuleSet())
}

func ValidateHTTPConfig(config []byte) ([]diagnostics.Finding, error) {
	return compatibility.ValidateHTTPConfig(config, ManagedRuleSet())
}

func DNSRuntimeFindings(config []byte, environment capabilities.Environment) []diagnostics.Finding {
	return capabilities.Resolver().DNSRuntimeFindings(config, environment)
}

func CurrentDNSRuntimeFindings(config []byte) []diagnostics.Finding {
	return capabilities.Resolver().CurrentDNSRuntimeFindings(config)
}

func readRawString(object map[string]json.RawMessage, key string) string {
	var value string
	_ = json.Unmarshal(object[key], &value)
	return value
}
