package outbounds

import (
	"encoding/json"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation/catalogstore"
	"gorm.io/gorm"
)

type ZapretReference struct {
	OutboundRef string `json:"outboundRef"`
	StrategyRef string `json:"strategyRef"`
	Enabled     bool   `json:"enabled"`
}

func ZapretReferences(db *gorm.DB) ([]ZapretReference, error) {
	var rows []model.Outbound
	if err := db.Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	refs := make([]ZapretReference, 0)
	for _, row := range rows {
		_, binding, err := zapretOptions(row)
		if err != nil {
			return nil, err
		}
		if binding != nil && binding.StrategyRef != "" && binding.StrategyRef != "none" {
			refs = append(refs, ZapretReference{binding.OutboundRef, binding.StrategyRef, binding.Enabled})
		}
	}
	return refs, nil
}

func ReadZapretCatalog(db *gorm.DB) (json.RawMessage, error) {
	return catalogstore.Read(db)
}
