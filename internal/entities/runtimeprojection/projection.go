// Package runtimeprojection binds Runtime eligibility to the Panel SQL view.
package runtimeprojection

import (
	"errors"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/config/entityprojection"
	runtimerefs "github.com/AviaryDevs/solovey-runtime/config/tagrefs"
	entitycapabilities "github.com/AviaryDevs/solovey-ui/internal/entities/capabilities"
	"github.com/AviaryDevs/solovey-ui/internal/singbox/tagrefs"
	"gorm.io/gorm"
)

type Entity = entityprojection.Entity
type ReferenceIssue = entityprojection.ReferenceIssue
type Report = entityprojection.Report
type Rejection = entityprojection.Rejection

// ServingRows binds the Runtime selection to the IDs of hydrated Panel rows.
type ServingRows func(id uint) bool

func BindSelection(selected []runtimerefs.Entity) ServingRows {
	ids := make(map[uint]struct{}, len(selected))
	for _, row := range selected {
		ids[row.ID] = struct{}{}
	}
	return func(id uint) bool {
		_, included := ids[id]
		return included
	}
}

func Included(category, panelType string) bool {
	return entitycapabilities.Resolve(category, panelType).Available
}

func InboundEligibility(rows []model.Inbound) (map[string]entitycapabilities.Fact, error) {
	return entitycapabilities.Resolver().InboundEligibility((tagrefs.ProjectionRows{Inbounds: rows}).Runtime().Inbounds)
}

func OutboundEligibility(rows []model.Outbound) (map[string]entitycapabilities.Fact, error) {
	return entitycapabilities.Resolver().OutboundEligibility((tagrefs.ProjectionRows{Outbounds: rows}).Runtime().Outbounds)
}

func ReadDesired(db *gorm.DB) (runtimerefs.ProjectionRows, error) {
	if db == nil {
		return runtimerefs.ProjectionRows{}, errors.New("entity persistence is unavailable")
	}
	var result runtimerefs.ProjectionRows
	for _, entry := range []struct {
		model any
		rows  *[]runtimerefs.Entity
	}{
		{&model.Inbound{}, &result.Inbounds}, {&model.Outbound{}, &result.Outbounds},
		{&model.Endpoint{}, &result.Endpoints}, {&model.Service{}, &result.Services},
	} {
		if !db.Migrator().HasTable(entry.model) {
			continue
		}
		if err := db.Model(entry.model).Select("id", "type", "tag", "options").Order("id").Scan(entry.rows).Error; err != nil {
			return runtimerefs.ProjectionRows{}, err
		}
	}
	return result, nil
}

func Stored(db *gorm.DB) ([]Entity, error) {
	rows, err := ReadDesired(db)
	if err != nil {
		return nil, err
	}
	selection, err := entitycapabilities.Resolver().Select(rows)
	return selection.Entities, err
}

// A nil base means the stored base for Panel edits, not for a supplied draft.
func ValidateReferences(db *gorm.DB, base []byte) (Report, error) {
	rows, err := ReadDesired(db)
	if err != nil {
		return Report{}, err
	}
	selection, err := entitycapabilities.Resolver().Select(rows)
	if err != nil {
		return Report{}, err
	}
	if base == nil && len(selection.Omitted) != 0 && db.Migrator().HasTable(&model.Setting{}) {
		var setting model.Setting
		if err := db.Model(&model.Setting{}).Where("key = ?", "config").Limit(1).Find(&setting).Error; err != nil {
			return Report{Omitted: selection.Omitted}, err
		}
		base = []byte(setting.Value)
	}
	return selection.ValidateReferences(base)
}
