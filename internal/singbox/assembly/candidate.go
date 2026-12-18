// Package assembly binds the shared candidate pipeline to Panel SQL and admission.
package assembly

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/config/baseconfig"
	"github.com/AviaryDevs/solovey-runtime/config/candidate"
	corecompat "github.com/AviaryDevs/solovey-runtime/config/compatibility"
	corerules "github.com/AviaryDevs/solovey-runtime/config/rules"
	"github.com/AviaryDevs/solovey-runtime/config/tagrefs"
	"github.com/AviaryDevs/solovey-runtime/config/tlschecks"
	"github.com/AviaryDevs/solovey-runtime/config/zapretcore"
	coreprovider "github.com/AviaryDevs/solovey-ui/core/provider"
	dbschema "github.com/AviaryDevs/solovey-ui/database/schema"
	entityendpoints "github.com/AviaryDevs/solovey-ui/internal/entities/endpoints"
	entityinbounds "github.com/AviaryDevs/solovey-ui/internal/entities/inbounds"
	entityoutbounds "github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
	runtimeprojection "github.com/AviaryDevs/solovey-ui/internal/entities/runtimeprojection"
	entityservices "github.com/AviaryDevs/solovey-ui/internal/entities/services"
	entitytls "github.com/AviaryDevs/solovey-ui/internal/entities/tls"
	singboxconfig "github.com/AviaryDevs/solovey-ui/internal/singbox/config"
	singboxvalidation "github.com/AviaryDevs/solovey-ui/internal/singbox/validation"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"github.com/AviaryDevs/solovey-ui/logger"
	"gorm.io/gorm"
)

type RuntimeProjection = candidate.Projection

func BuildCandidateProjectionFromDB(db *gorm.DB, data string, upgrade bool) (RuntimeProjection, error) {
	return buildCandidateProjectionFromDB(db, data, upgrade, entityoutbounds.RenderSelectedConfig)
}

func BuildCoreStartupFromDB(db *gorm.DB, admit entityoutbounds.ZapretBatchAdmitter) ([]byte, error) {
	bound, err := entityoutbounds.CheckZapretStartup(db, admit != nil)
	if err != nil {
		return nil, err
	}
	render := entityoutbounds.RenderSelectedConfig
	if bound {
		tun, err := InstalledZapretTUNRequest(db)
		if err != nil {
			return nil, err
		}
		render = func(tx *gorm.DB, selected runtimeprojection.ServingRows) ([]json.RawMessage, error) {
			return entityoutbounds.GetAllRuntimeConfig(tx, selected, func(input zapretactivation.Validation) (entityoutbounds.ZapretStartupAdmission, error) {
				input.TUN = tun
				return admit(input)
			})
		}
	}
	projection, err := buildCandidateProjectionFromDB(db, "", true, render)
	if err != nil {
		return nil, err
	}
	if err := validateZapretCoreProfile(projection.Config, bound); err != nil {
		return nil, err
	}
	return singboxconfig.PrepareRuntimeAssets(projection.Config)
}

// ValidateCoreRestartFromDB checks the same desired candidate without starting
// a Core, acquiring a Zapret generation or returning a runnable config.
func ValidateCoreRestartFromDB(db *gorm.DB, zapretReady bool) error {
	bound, err := entityoutbounds.CheckZapretStartup(db, zapretReady)
	if err != nil {
		return err
	}
	render := entityoutbounds.RenderSelectedConfig
	if bound {
		render = entityoutbounds.ProjectZapretForValidation
	}
	projection, err := buildCandidateProjectionFromDB(db, "", true, render)
	if err != nil {
		return err
	}
	var selected map[string]bool
	if bound {
		requests, err := entityoutbounds.ZapretRequests(db)
		if err != nil {
			return err
		}
		selected = selectedZapretOutbounds(requests)
	}
	if err := validateZapretCoreProfile(projection.Config, bound); err != nil {
		return err
	}
	if bound {
		if singboxvalidation.ValidateConfigShape(projection.Config) != nil {
			return fmt.Errorf("%w: the pinned Core rejected the candidate", entityoutbounds.ErrZapretPacketPathUnqualified)
		}
	}
	if err := corecompat.ValidateDialedDNSDetours(projection.Config, selected, coreprovider.Current().ID == "shtorm-extended"); err != nil {
		return err
	}
	_, err = singboxconfig.PrepareRuntimeAssets(projection.Config)
	return err
}

func selectedZapretOutbounds(requests []zapretactivation.Request) map[string]bool {
	selected := make(map[string]bool, len(requests))
	for _, request := range requests {
		selected[request.OutboundRef] = true
	}
	return selected
}

func validateZapretCoreProfile(config []byte, bound bool) error {
	var profile zapretcore.CoreProfile
	if err := json.Unmarshal(config, &profile); err != nil {
		return err
	}
	if _, err := installedZapretTUNRequest(profile.Inbounds, bound); err != nil {
		return err
	}
	if !bound {
		return nil
	}
	return profile.ValidateRoute()
}

// ValidateHeldRestoreCandidate checks the complete offline provider config
// without exporting a configuration that could be passed to Core.Start.
func ValidateHeldRestoreCandidate(db *gorm.DB, projectFiles func([]byte) ([]byte, error)) error {
	projection, err := buildCandidateProjectionFromDB(db, "", false, entityoutbounds.ProjectHeldRestoreForValidation)
	if err != nil {
		return err
	}
	if err := singboxvalidation.ValidateConfigShape(projection.Config); err != nil {
		return err
	}
	config, err := projectFiles(projection.Config)
	if err != nil {
		return err
	}
	return singboxvalidation.ValidateConfig(config)
}

func buildCandidateProjectionFromDB(db *gorm.DB, data string, upgrade bool, renderOutbounds func(*gorm.DB, runtimeprojection.ServingRows) ([]json.RawMessage, error)) (RuntimeProjection, error) {
	if db == nil {
		return RuntimeProjection{}, errors.New("database is not initialized")
	}
	stored := len(data) == 0
	if upgrade && stored {
		legacy, err := dbschema.LegacyProjection(db)
		if err != nil {
			return RuntimeProjection{}, err
		}
		upgrade = legacy
	}
	if stored {
		var setting model.Setting
		result := db.Model(&model.Setting{}).Where("key = ?", "config").Limit(1).Find(&setting)
		if result.Error != nil {
			return RuntimeProjection{}, result.Error
		}
		if result.RowsAffected == 0 {
			data = baseconfig.DefaultBaseConfig
		} else {
			data = setting.Value
		}
	}
	render := func(table any, read func(*gorm.DB, runtimeprojection.ServingRows) ([]json.RawMessage, error)) candidate.RenderSection {
		return func(rows []tagrefs.Entity) ([]json.RawMessage, error) {
			return optionalSection(db, table, func() ([]json.RawMessage, error) {
				return read(db, runtimeprojection.BindSelection(rows))
			})
		}
	}
	return candidate.Build(candidate.Input{
		Base: []byte(data), Upgrade: upgrade,
		ReadDesired: func() (tagrefs.ProjectionRows, error) { return runtimeprojection.ReadDesired(db) },
		Inbounds: render(&model.Inbound{}, func(tx *gorm.DB, selected runtimeprojection.ServingRows) ([]json.RawMessage, error) {
			return entityinbounds.RenderSelectedConfig(tx, entityinbounds.StoredUsers{}, selected)
		}),
		Outbounds:                render(&model.Outbound{}, renderOutbounds),
		Services:                 render(&model.Service{}, entityservices.RenderSelectedConfig),
		Endpoints:                render(&model.Endpoint{}, entityendpoints.RenderSelectedConfig),
		ReadCertificateProviders: func() ([]tlschecks.ProviderDefinition, error) { return entitytls.ReadProviderDefinitions(db) },
		ObserveRuleUpgrade: func(finding corerules.RuleFinding) {
			logger.Warningf("config rule compatibility: %s [%s]: %s", finding.Path, finding.Code, finding.Message)
		},
	}, singboxvalidation.Policy())
}

func optionalSection(db *gorm.DB, model any, render func() ([]json.RawMessage, error)) ([]json.RawMessage, error) {
	if !db.Migrator().HasTable(model) {
		return []json.RawMessage{}, nil
	}
	return render()
}
