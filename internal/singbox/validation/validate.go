package validation

import (
	"github.com/AviaryDevs/solovey-runtime/config/candidate"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	"github.com/AviaryDevs/solovey-runtime/core/configcheck"
	"github.com/AviaryDevs/solovey-ui/internal/entities/capabilities"
	"github.com/AviaryDevs/solovey-ui/internal/entities/ssmcache"
	entitytls "github.com/AviaryDevs/solovey-ui/internal/entities/tls"
	singboxconfig "github.com/AviaryDevs/solovey-ui/internal/singbox/config"
)

func Policy() candidate.Policy {
	return candidate.Policy{
		Entities: capabilities.Resolver(), ManagedRuleSet: singboxconfig.ManagedRuleSet(),
		SSMCacheRoot: ssmcache.Root(), AdmitTLS: entitytls.PanelTLSAdmission,
		ValidateCertificateProvider: entitytls.ValidateProviderDefinition,
	}
}

func OwnerOptionsFindings(source []byte) []diagnostics.Finding {
	return Policy().OwnerOptionsFindings(source)
}

func ValidateConfig(sbConfig []byte) error {
	return (configcheck.DryChecker{Policy: Policy()}).ValidateConfig(sbConfig)
}

func ValidateConfigShape(sbConfig []byte) error {
	return (configcheck.DryChecker{Policy: Policy()}).ValidateConfigShape(sbConfig)
}
