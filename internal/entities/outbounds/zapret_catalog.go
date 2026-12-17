//go:build !minimal && !without_zapret

package outbounds

import (
	"fmt"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	zapretdnspath "github.com/AviaryDevs/solovey-component-zapret/binding/dnspath"
	runtimerefs "github.com/AviaryDevs/solovey-runtime/config/tagrefs"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	"github.com/AviaryDevs/solovey-runtime/core/registry"
	"github.com/AviaryDevs/solovey-ui/internal/singbox/tagrefs"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation/catalogstore"
	C "github.com/sagernet/sing-box/constant"
	"gorm.io/gorm"
)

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
	requirements, err := zapretdnspath.DNSRequirements([]byte(base.Value), tags, zapretdnspath.Capabilities{
		WithQUIC: C.WithQUIC,
		DNSCrypt: registry.Resolve("dns", "sdns").Available(),
	})
	if err != nil {
		return result, err
	}
	result.DNS, err = projectZapretDNSRequirements(requirements)
	if err != nil {
		return result, err
	}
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

func projectZapretDNSRequirements(source map[string][]zapretdnspath.DNSPathRequirement) (map[string][]zapretactivation.DNSPathRequirement, error) {
	if len(source) == 0 {
		return nil, nil
	}
	result := make(map[string][]zapretactivation.DNSPathRequirement, len(source))
	for ref, requirements := range source {
		for _, requirement := range requirements {
			family, err := projectZapretDNSFamily(requirement.Family)
			if err != nil {
				return nil, err
			}
			result[ref] = append(result[ref], zapretactivation.DNSPathRequirement{
				Port: requirement.Port, Family: family, QUIC: requirement.QUIC,
				PlainUDP: requirement.PlainUDP, DatagramOnly: requirement.DatagramOnly,
			})
		}
	}
	return result, nil
}

func projectZapretDNSFamily(family zapretdnspath.DNSFamily) (zapretactivation.DNSFamily, error) {
	switch family {
	case zapretdnspath.DNSFamilyFromProfile:
		return zapretactivation.DNSFamilyFromProfile, nil
	case zapretdnspath.DNSFamilyIPv4:
		return zapretactivation.DNSFamilyIPv4, nil
	case zapretdnspath.DNSFamilyIPv6:
		return zapretactivation.DNSFamilyIPv6, nil
	default:
		return 0, fmt.Errorf("Zapret DNS requirement has unsupported address family %d", family)
	}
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
		if row.Type != shared.FailoverType {
			continue
		}
		final, err := shared.FinalTag(row.Options, direct)
		if err != nil {
			return false, err
		}
		if selected[final] {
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
