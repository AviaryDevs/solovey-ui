// Package tagrefs reads reference-bearing rows in the caller's Panel transaction.
// Runtime resolves their configuration semantics.
package tagrefs

import (
	"github.com/AviaryDevs/solovey-backend/storage/model"
	runtimerefs "github.com/AviaryDevs/solovey-runtime/config/tagrefs"
	"gorm.io/gorm"
)

func Inbound(tx *gorm.DB, tag string) ([]runtimerefs.TagReference, error) {
	rows, err := ssmServiceRows(tx)
	if err != nil {
		return nil, err
	}
	refs := runtimerefs.ScanServiceInboundReferences(projectServices(rows), tag)
	if tx.Migrator().HasTable(&model.Inbound{}) {
		var inbounds []model.Inbound
		if err := tx.Select("id", "type", "tag", "options").Find(&inbounds).Error; err != nil {
			return nil, err
		}
		groups, err := runtimerefs.ScanInboundGroups(projectInbounds(inbounds), tag)
		if err != nil {
			return nil, err
		}
		refs = append(refs, groups...)
	}
	return refs, nil
}

func SSMCascadeServiceIDs(tx *gorm.DB, inboundTag string) ([]uint, error) {
	rows, err := ssmServiceRows(tx)
	if err != nil {
		return nil, err
	}
	return runtimerefs.SSMBindings(projectServices(rows), inboundTag), nil
}

func ssmServiceRows(tx *gorm.DB) ([]model.Service, error) {
	var rows []model.Service
	err := tx.Model(model.Service{}).Select("id", "type", "tag", "options").
		Where("type = ?", "ssm-api").Find(&rows).Error
	return rows, err
}

// Outbound scans the whole outbound namespace. sing-box resolves
// outbounds and endpoints by tag in one namespace, so both tables must be
// considered together with service detours and base config references.
func Outbound(tx *gorm.DB, tag string, excludeOutboundID uint, excludeEndpointID uint) ([]runtimerefs.TagReference, error) {
	var outbounds []model.Outbound
	if err := tx.Model(model.Outbound{}).Select("id", "type", "tag", "options").Find(&outbounds).Error; err != nil {
		return nil, err
	}
	refs := runtimerefs.ScanOutboundReferences(projectOutbounds(outbounds), tag, excludeOutboundID)

	var endpoints []model.Endpoint
	if err := tx.Model(model.Endpoint{}).Select("id", "type", "tag", "options").Find(&endpoints).Error; err != nil {
		return nil, err
	}
	refs = append(refs, runtimerefs.ScanEndpointReferences(projectEndpoints(endpoints), tag, excludeEndpointID)...)

	var services []model.Service
	if err := tx.Model(model.Service{}).Select("id", "type", "tag", "options").Find(&services).Error; err != nil {
		return nil, err
	}
	refs = append(refs, runtimerefs.ScanServiceOutboundReferences(projectServices(services), tag)...)

	blob, err := configBlobFrom(tx)
	if err != nil {
		return nil, err
	}
	blobRefs, err := runtimerefs.ScanBaseOutboundReferences(blob, tag)
	if err != nil {
		return nil, err
	}
	return append(refs, blobRefs...), nil
}

func configBlobFrom(tx *gorm.DB) ([]byte, error) {
	var stored model.Setting
	result := tx.Model(model.Setting{}).Where("key = ?", "config").Limit(1).Find(&stored)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return []byte(stored.Value), nil
}

// Service references are eagerly bound by the DNS transport owner.
func Service(tx *gorm.DB, tag string) ([]runtimerefs.TagReference, error) {
	if !tx.Migrator().HasTable(&model.Setting{}) {
		return nil, nil
	}
	base, err := configBlobFrom(tx)
	if err != nil {
		return nil, err
	}
	return runtimerefs.ScanBaseReferences(base, "services", tag)
}
