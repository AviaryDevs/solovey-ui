// Package formats binds Runtime client serializers to Panel policy and storage.
package formats

import (
	"bytes"

	settingcatalog "github.com/AviaryDevs/solovey-backend/settings/catalog"
	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	shared "github.com/AviaryDevs/solovey-runtime/subscriptions/formats"
	"github.com/AviaryDevs/solovey-ui/internal/singbox/validation"
	"gorm.io/gorm"
)

type JSONExtensionCompatibility = shared.JSONExtensionCompatibility

func PrepareJSONExtensionUpgrade(extension []byte) (JSONExtensionCompatibility, error) {
	return shared.PrepareJSONExtensionUpgrade(extension, validation.Policy())
}

func CanonicalJSONExtension(extension []byte) (JSONExtensionCompatibility, error) {
	return shared.CanonicalJSONExtension(extension, validation.Policy())
}

// StageStoredUpgrade adapts this owner's setting inside the existing caller
// transaction; semantic transforms and classification stay with core owners.
func StageStoredUpgrade(tx *gorm.DB) ([]diagnostics.Finding, error) {
	if !tx.Migrator().HasTable(&model.Setting{}) {
		return nil, nil
	}
	var row model.Setting
	query := tx.Where("key = ?", settingcatalog.SubJsonExtKey).Limit(1).Find(&row)
	if query.Error != nil || query.RowsAffected == 0 {
		return nil, query.Error
	}
	prepared, err := PrepareJSONExtensionUpgrade([]byte(row.Value))
	if err == nil && !bytes.Equal(prepared.Candidate, []byte(row.Value)) {
		err = tx.Model(&model.Setting{}).Where("key = ?", row.Key).Update("value", string(prepared.Candidate)).Error
	}
	return prepared.Findings, err
}
