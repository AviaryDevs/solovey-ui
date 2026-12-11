//go:build !minimal

package importxui

import (
	"context"
	"fmt"
	"github.com/AviaryDevs/solovey-component-import-xui/application"
	"strings"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	entitycapabilities "github.com/AviaryDevs/solovey-ui/internal/entities/capabilities"
	"gorm.io/gorm"
)

var ErrPlanInvalid = application.ErrPlanInvalid

// validateSubmittedPlan treats the browser-supplied plan as a choice overlay,
// never as migration authority. Source identities, previews, warnings and the
// set of rows are rebuilt from the uploaded database and current destination;
// the caller may only choose a valid action and, for explicitly renameable
// entity kinds, a valid destination identity.
func validateSubmittedPlan(ctx context.Context, db *gorm.DB, srcPath string, submitted MigrationPlan, injected ...*entitycapabilities.Snapshot) (MigrationPlan, error) {
	if db == nil || strings.TrimSpace(submitted.Source.Hash) == "" {
		return MigrationPlan{}, ErrPlanInvalid
	}
	strategy := Strategy(submitted.Defaults.Strategy)
	if err := strategy.Validate(); err != nil {
		return MigrationPlan{}, fmt.Errorf("%w: %v", ErrPlanInvalid, err)
	}
	adminMode := AdminMode(submitted.Defaults.AdminMode)
	if err := adminMode.Validate(); err != nil {
		return MigrationPlan{}, fmt.Errorf("%w: %v", ErrPlanInvalid, err)
	}
	var target *entitycapabilities.Snapshot
	if len(injected) > 0 {
		target = injected[0]
	}
	canonical, err := Plan(srcPath, PlanOptions{
		TargetCapabilities: target,
		Context:            ctx,
		Strategy:           strategy,
		IncludeSettings:    submitted.Defaults.IncludeSettings,
		AdminMode:          adminMode,
		OnlyNew:            submitted.Defaults.OnlyNew,
		IncludeHistory:     submitted.Defaults.IncludeHistory,
		IncludeRouting:     submitted.Defaults.IncludeRouting,
	})
	if err != nil {
		return MigrationPlan{}, err
	}
	return application.ApplyChoices(*canonical, submitted, func(kind, target string) (bool, error) {
		return planDestinationConflict(db, kind, target)
	})
}

func planDestinationConflict(db *gorm.DB, kind, target string) (bool, error) {
	var count int64
	var query *gorm.DB
	switch kind {
	case KindTLS:
		query = db.Model(&model.Tls{}).Where("name = ?", target)
	case KindInbound:
		query = db.Model(&model.Inbound{}).Where("tag = ?", target)
	case KindEndpoint:
		if err := db.Model(&model.Endpoint{}).Where("tag = ?", target).Count(&count).Error; err != nil {
			return false, err
		}
		var outboundCount int64
		if err := db.Model(&model.Outbound{}).Where("tag = ?", target).Count(&outboundCount).Error; err != nil {
			return false, err
		}
		return count+outboundCount != 0, nil
	case KindClient:
		query = db.Model(&model.Client{}).Where("name = ?", target)
	case KindAdmin:
		query = db.Model(&model.User{}).Where("username = ?", target)
	default:
		return false, ErrPlanInvalid
	}
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count != 0, nil
}
