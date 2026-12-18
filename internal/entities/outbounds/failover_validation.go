package outbounds

import (
	"github.com/AviaryDevs/solovey-backend/security/ssrf"
	"github.com/AviaryDevs/solovey-backend/storage/model"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	"gorm.io/gorm"
	"net/netip"
	"net/url"
)

func validateFailoverGroup(db *gorm.DB, outbound model.Outbound) error {
	return shared.ValidateGroup(outbound.Tag, outbound.Options, func() (map[string]string, error) {
		var rows []model.Outbound
		if err := db.Model(model.Outbound{}).Select("tag", "type").Find(&rows).Error; err != nil {
			return nil, err
		}
		types := make(map[string]string, len(rows))
		for _, row := range rows {
			types[row.Tag] = row.Type
		}
		return types, nil
	}, func(target *url.URL) bool {
		addr, err := netip.ParseAddr(target.Hostname())
		return err != nil || !ssrf.IsInfrastructureAddr(addr)
	})
}
