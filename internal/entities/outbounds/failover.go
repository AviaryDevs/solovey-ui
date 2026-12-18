package outbounds

import (
	"github.com/AviaryDevs/solovey-backend/storage/model"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	C "github.com/sagernet/sing-box/constant"
	"gorm.io/gorm"
)

// LoadFailoverGroups reads Panel's persisted outbounds, including disabled
// groups. Runtime owns their interpretation and execution.
func LoadFailoverGroups(db *gorm.DB) ([]shared.Group, error) {
	var rows []model.Outbound
	if err := db.Model(model.Outbound{}).Where("type = ?", shared.FailoverType).Find(&rows).Error; err != nil {
		return nil, err
	}
	groups := make([]shared.Group, 0, len(rows))
	direct := DirectFallbackTag(db)
	for _, row := range rows {
		group, err := shared.DecodeGroup(row.Tag, row.Options, direct)
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, nil
}

// DirectFallbackTag resolves the current Panel direct candidates using the
// established stable SQL ordering. Inaccessible storage yields no evidence.
func DirectFallbackTag(db *gorm.DB) string {
	var tags []string
	if err := db.Model(model.Outbound{}).Where("type = ?", C.TypeDirect).Order("tag").Pluck("tag", &tags).Error; err != nil {
		return ""
	}
	return shared.PreferredDirectTag(tags)
}
