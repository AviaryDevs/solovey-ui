package netentity

import (
	"encoding/json"

	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	"github.com/AviaryDevs/solovey-runtime/core/entityapply"
	entityoutbounds "github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"

	"gorm.io/gorm"
)

type OutboundService struct {
	Core entityoutbounds.Core
}

func (o *OutboundService) GetAll() (*[]map[string]interface{}, error) {
	return entityoutbounds.GetAll(dbsqlite.DB())
}

func (o *OutboundService) GetAllConfig(db *gorm.DB) ([]json.RawMessage, error) {
	return entityoutbounds.GetAllConfig(db)
}

func (s *OutboundService) SaveWithCoreChange(tx *gorm.DB, act string, data json.RawMessage) (*entityapply.Change, error) {
	return entityoutbounds.Save(tx, act, data)
}

func (s *OutboundService) RestartOutbounds(tx *gorm.DB, ids []uint) error {
	return entityoutbounds.Restart(tx, ids, s.Core)
}

func (s *OutboundService) RemoveOutboundsFromCore(tags []string) error {
	return entityoutbounds.RemoveFromCore(tags, s.Core)
}
