package entitytls

import (
	"encoding/json"
	"fmt"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	"github.com/AviaryDevs/solovey-runtime/config/tlschecks"
	"gorm.io/gorm"
)

// PrepareOptionsUpgrade removes only the ECH fields proven inert in both
// accepted core versions. It preserves every other TLS credential and choice.
func PrepareOptionsUpgrade(path string, source json.RawMessage) (json.RawMessage, []diagnostics.Finding, error) {
	return tlschecks.PrepareOptionsUpgrade(path, source)
}

// StageStoredUpgrade changes only the caller's unpublished migration view.
// Provider extraction and envelope lifecycle remain owned by this package.
func StageStoredUpgrade(tx *gorm.DB) ([]diagnostics.Finding, error) {
	definitions, err := ReadProviderDefinitions(tx)
	if err != nil {
		return nil, err
	}
	var profiles []model.Tls
	if tx.Migrator().HasTable(&model.Tls{}) {
		if err := tx.Order("id").Find(&profiles).Error; err != nil {
			return nil, err
		}
	}
	findings := []diagnostics.Finding{}
	for i := range profiles {
		for _, side := range []struct {
			name string
			raw  *json.RawMessage
		}{{"server", &profiles[i].Server}, {"client", &profiles[i].Client}} {
			candidate, local, err := PrepareOptionsUpgrade(fmt.Sprintf("tls[%d].%s", profiles[i].Id, side.name), *side.raw)
			findings = append(findings, local...)
			if err != nil {
				return findings, err
			}
			*side.raw = candidate
		}
	}
	prepared, err := PrepareProviderUpgrade(profiles, definitions)
	findings = append(findings, prepared.Findings...)
	if err != nil {
		return findings, err
	}
	if err := tx.AutoMigrate(&model.TLSCertificateProvider{}); err != nil {
		return findings, err
	}
	if err := WriteProviderDefinitions(tx, prepared.Providers); err != nil {
		return findings, err
	}
	for _, row := range prepared.Profiles {
		if err := tx.Model(&model.Tls{}).Where("id = ?", row.Id).Updates(map[string]any{"server": row.Server, "client": row.Client}).Error; err != nil {
			return findings, err
		}
	}
	return findings, nil
}

func CompatibilityCatalogue() []diagnostics.CompatibilityFact {
	return []diagnostics.CompatibilityFact{
		{ID: "DEP-09", Consumer: "tls.acme/certificate_provider; certificate_providers", Classification: "DEPRECATED_ACCEPTED", Policy: "One encrypted TLS-owned provider store, deterministic identity and legacy inline runtime semantics; conflicts are manual."},
		{ID: "DEP-11", Consumer: "tls.ech.pq_signature_schemes_enabled/dynamic_record_sizing_disabled", Classification: "NO_OP", Policy: "Remove proven inert boolean flags; retain active ECH keys and config."},
	}
}
