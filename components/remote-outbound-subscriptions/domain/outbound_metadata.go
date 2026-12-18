//go:build !minimal

package remote

import (
	"github.com/AviaryDevs/solovey-backend/storage/model"
	feature "github.com/AviaryDevs/solovey-component-remote-outbound-subscriptions/domain"
	"gorm.io/gorm"
)

func AnnotateManagedOutboundMetadata(tx *gorm.DB, outbounds []map[string]interface{}) error {
	if len(outbounds) == 0 {
		return nil
	}
	targets := feature.IndexOutboundMetadata(outbounds)
	if err := annotateMissingOutboundMetadata(tx, targets); err != nil {
		return err
	}
	if !tx.Migrator().HasTable(&RemoteOutboundConnection{}) ||
		!tx.Migrator().HasTable(&RemoteOutboundSubscription{}) ||
		!tx.Migrator().HasTable(&RemoteOutboundGroupConnection{}) ||
		!tx.Migrator().HasTable(&RemoteOutboundGroup{}) {
		return nil
	}
	return annotateManagedOutboundMetadata(tx, targets)
}

func annotateMissingOutboundMetadata(tx *gorm.DB, targets feature.MetadataTargets) error {
	var rows []model.Outbound
	if err := tx.Model(model.Outbound{}).
		Where("remote_missing = ?", true).
		Where("id IN ? OR tag IN ?", targets.IDs, targets.Tags).
		Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		targets.AnnotateMissing(row.Id, row.Tag, row.RemoteMissingSource, row.RemoteMissingReason)
	}
	return nil
}

func annotateManagedOutboundMetadata(tx *gorm.DB, targets feature.MetadataTargets) error {
	var rows []struct {
		OutboundId       *uint
		OutboundTag      string
		ConnectionName   string
		SubscriptionName string
		GroupName        string
	}
	if err := tx.Table("remote_outbound_connections").
		Select("remote_outbound_connections.outbound_id, remote_outbound_connections.outbound_tag, remote_outbound_connections.name AS connection_name, remote_outbound_subscriptions.name AS subscription_name, remote_outbound_groups.name AS group_name").
		Joins("LEFT JOIN remote_outbound_subscriptions ON remote_outbound_subscriptions.id = remote_outbound_connections.subscription_id").
		Joins("LEFT JOIN remote_outbound_group_connections ON remote_outbound_group_connections.connection_id = remote_outbound_connections.id").
		Joins("LEFT JOIN remote_outbound_groups ON remote_outbound_groups.id = remote_outbound_group_connections.group_id").
		Where("remote_outbound_connections.synced = ?", true).
		Where("remote_outbound_connections.outbound_id IN ? OR remote_outbound_connections.outbound_tag IN ?", targets.IDs, targets.Tags).
		Scan(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		var id uint
		if row.OutboundId != nil {
			id = *row.OutboundId
		}
		targets.AnnotateManaged(id, row.OutboundTag, row.GroupName)
	}
	return nil
}
