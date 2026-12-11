//go:build !minimal

package blockcheck

import (
	"github.com/AviaryDevs/solovey-backend/settings/store"
	"github.com/AviaryDevs/solovey-backend/storage/model"
	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	"github.com/AviaryDevs/solovey-component-blockcheck/panelstore"
	"gorm.io/gorm"
)

var storage = panelstore.New(panelSettings{})

// panelSettings binds feature-owned persistence to the admitted Panel transaction.
type panelSettings struct{}

func (panelSettings) Read(tx *gorm.DB, key string) (string, bool, error) {
	var row model.Setting
	result := tx.Where("key = ?", key).Limit(1).Find(&row)
	return row.Value, result.RowsAffected != 0, result.Error
}

func (panelSettings) Write(tx *gorm.DB, key, value string) error {
	return store.UpsertValue(tx, key, value)
}

func (panelSettings) Delete(tx *gorm.DB, keys ...string) error {
	return tx.Where("key IN ?", keys).Delete(&model.Setting{}).Error
}

func (panelSettings) ReserveWrite(tx *gorm.DB) error {
	return dbsqlite.ReserveWrite(tx)
}
