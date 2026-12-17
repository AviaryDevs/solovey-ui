package entitytls

import (
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	"github.com/AviaryDevs/solovey-runtime/config/tlschecks"
)

func PrepareBaseProviders(source []byte, stored []ProviderDefinition) ([]byte, []ProviderDefinition, []diagnostics.Finding, error) {
	return tlschecks.PrepareBaseProviders(source, stored, ValidateProviderDefinition)
}

func ProjectCertificateProviders(source []byte, definitions []ProviderDefinition) (tlschecks.CertificateProjection, error) {
	return tlschecks.ProjectCertificateProviders(source, definitions, ValidateProviderDefinition)
}

// CertificateConfigFindings applies Panel admission to direct Core JSON too;
// a registered Core constructor is not authorization to activate it.
func CertificateConfigFindings(source []byte) []diagnostics.Finding {
	projection, _ := ProjectCertificateProviders(source, nil)
	return projection.Findings
}
