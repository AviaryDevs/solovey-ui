package outbounds

import (
	"encoding/json"
	"errors"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	entityidentity "github.com/AviaryDevs/solovey-ui/internal/entities/identity"
	C "github.com/sagernet/sing-box/constant"
	"gorm.io/gorm"
)

// EnsureDefault owns the initial direct fallback fact. It preserves any
// operator-defined non-empty outbound set and fills an existing empty schema
// as well as a fresh installation.
func EnsureDefault(db *gorm.DB) error {
	if db == nil {
		return errors.New("outbound persistence is unavailable")
	}
	var count int64
	if err := db.Model(&model.Outbound{}).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return nil
	}
	if err := entityidentity.EnsureOutboundTagAvailable(db, shared.DirectTag, 0, 0); err != nil {
		return err
	}
	return db.Create(&model.Outbound{
		SortOrder: 1,
		Type:      C.TypeDirect,
		Tag:       shared.DirectTag,
		Options:   json.RawMessage(`{}`),
	}).Error
}
