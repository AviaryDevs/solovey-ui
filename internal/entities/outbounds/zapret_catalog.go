package outbounds

import (
	"encoding/json"
	"fmt"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	runtimerefs "github.com/AviaryDevs/solovey-runtime/config/tagrefs"
	singboxconfig "github.com/AviaryDevs/solovey-ui/internal/singbox/config"
	"github.com/AviaryDevs/solovey-ui/internal/singbox/tagrefs"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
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

// ZapretValidation binds the selected definitions to the same writer snapshot
// as the bindings. The broker independently verifies the sealed definitions,
// the selected Lua sources, and the installed operator's delegation.
func ZapretValidation(db *gorm.DB, requests []zapretactivation.Request) (zapretactivation.Validation, error) {
	result := zapretactivation.Validation{Bindings: requests}
	if len(requests) == 0 {
		return result, nil
	}
	var base model.Setting
	if err := db.Where("key = ?", "config").Limit(1).Find(&base).Error; err != nil {
		return result, err
	}
	tags := make(map[string]bool, len(requests))
	for _, request := range requests {
		// A proxy detour carries DNS inside its already admitted transport.
		// The DNS server's port is the packet scope only when dialing directly.
		if request.Outer.Kind == "" {
			tags[request.OutboundRef] = true
		}
	}
	requirements, err := singboxconfig.ZapretDNSRequirements([]byte(base.Value), tags)
	if err != nil {
		return result, err
	}
	result.DNS = requirements
	if result.AllowsManagedLocalDirect() {
		result.RequireStrict, err = zapretRequiresStrictConsumers(db, []byte(base.Value), tags)
		if err != nil {
			return result, err
		}
	}
	managed := false
	for _, request := range requests {
		managed = managed || zapretactivation.ManagedStrategyRef(request.StrategyRef)
	}
	if !managed {
		return result, nil
	}
	if err := catalogstore.LoadSelected(db, &result); err != nil {
		return result, fmt.Errorf("%w: %w", ErrZapretPacketPathUnqualified, err)
	}
	return result, nil
}

// Only the ordinary router may select a managed Direct. Other Outbounds,
// group failover, DNS and background services must retain their own policy.
func zapretRequiresStrictConsumers(db *gorm.DB, base []byte, selected map[string]bool) (bool, error) {
	var rows tagrefs.ProjectionRows
	if err := db.Select("id", "type", "tag", "options").Find(&rows.Outbounds).Error; err != nil {
		return false, err
	}
	if db.Migrator().HasTable(&model.Endpoint{}) {
		if err := db.Select("id", "type", "tag", "options").Find(&rows.Endpoints).Error; err != nil {
			return false, err
		}
	}
	if db.Migrator().HasTable(&model.Service{}) {
		if err := db.Select("id", "type", "tag", "options").Find(&rows.Services).Error; err != nil {
			return false, err
		}
	}
	direct := DirectFallbackTag(db)
	for _, row := range rows.Outbounds {
		if row.Type != FailoverType {
			continue
		}
		opts, err := parseFailoverOptions(row.Options)
		if err != nil {
			return false, err
		}
		if selected[opts.finalTag(direct)] {
			return true, nil
		}
	}
	configuration := rows.Runtime()
	for tag := range selected {
		refs, err := runtimerefs.ProjectedReferences(base, configuration, "outbounds", tag)
		if err != nil {
			return false, err
		}
		for _, ref := range refs {
			switch ref.Kind {
			case "route rule", "route final":
				// Preserve normal, explicit Routing decisions. No fallback is added.
			default:
				return true, nil
			}
		}
	}
	return false, nil
}
