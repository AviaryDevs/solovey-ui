package supervisor

import (
	"context"
	"errors"
	"fmt"
	"sync"

	hostlifecycle "github.com/AviaryDevs/solovey-host/componenthost"
	"github.com/AviaryDevs/solovey-host/componenthost/migrations"

	componentmigrations "github.com/AviaryDevs/solovey-backend/storage/componentmigration"
	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	"github.com/AviaryDevs/solovey-ui/componenthost"
	"github.com/AviaryDevs/solovey-ui/componenthost/enabledstate"
	"github.com/AviaryDevs/solovey-ui/componenthost/installstate"
	"github.com/AviaryDevs/solovey-ui/componenthost/lifecycle"
	"github.com/AviaryDevs/solovey-ui/componenthost/registry"
	"github.com/AviaryDevs/solovey-ui/componenthost/state"
	"github.com/AviaryDevs/solovey-ui/internal/components/manifest"
)

type Supervisor struct {
	host                componenthost.Deps
	installedComponents func() ([]registry.Component, error)
	activeComponents    func() ([]registry.Component, error)

	lifecycle *hostlifecycle.Supervisor
}

var componentMigrationMu sync.Mutex

func New(host componenthost.Deps) *Supervisor {
	return newSupervisor(host, state.NewLifecyclePublisher())
}

func newSupervisor(host componenthost.Deps, publisher hostlifecycle.LifecyclePublisher) *Supervisor {
	return &Supervisor{
		host:                host,
		installedComponents: installedComponents,
		activeComponents:    activeComponents,
		lifecycle:           hostlifecycle.NewSupervisor(publisher, state.InvalidateActiveCache),
	}
}

func (s *Supervisor) Migrate(ctx context.Context) error {
	if s == nil {
		return nil
	}
	componentMigrationMu.Lock()
	defer componentMigrationMu.Unlock()
	ctx, release, err := dbsqlite.AcquireOperation(ctx)
	if err != nil {
		return err
	}
	defer release()
	var joined error
	db := dbsqlite.DB()
	if err := componentmigrations.EnsureJournal(db); err != nil {
		return err
	}
	installedOwners, err := installstate.InstalledComponents()
	if err != nil {
		return err
	}
	for _, owner := range installedOwners {
		if _, available := registry.ComponentByID(owner.ID); !available {
			_ = componentmigrations.RecordUnavailableOwner(db, componentmigrations.InstalledOwner{ID: owner.ID, Delivery: string(owner.Delivery)})
			return fmt.Errorf("installed component owner %q is unavailable; migrations fail closed", owner.ID)
		}
	}
	components, err := s.installed()
	if err != nil {
		return err
	}
	for _, component := range components {
		step, err := migrations.StepFor(component.Manifest)
		if err != nil {
			return err
		}
		var validate func() error
		if component.Durable != nil {
			validate = func() error { return component.Durable.ValidateLive(ctx) }
		}
		migrate := func() error {
			if component.Durable != nil {
				return hostlifecycle.CallLifecycle(component.Manifest.ID, "migrate", func() error { return component.Durable.Migrate(ctx) })
			}
			if migrator, ok := component.Lifecycle.(lifecycle.Migrator); ok {
				return hostlifecycle.CallLifecycle(component.Manifest.ID, "migrate", func() error {
					return migrator.Migrate(ctx, lifecycle.Context{Host: s.host})
				})
			}
			return nil
		}
		applied, runErr, admissionErr := migrations.Execute(step,
			func(step migrations.Step) (bool, error) { return componentmigrations.BeginStep(db, step) },
			func(step migrations.Step, err error) error { return componentmigrations.FinishStep(db, step, err) },
			migrate, validate, func(step migrations.Step) error { return componentmigrations.RecordValidationFailure(db, step) },
		)
		if admissionErr != nil {
			return fmt.Errorf("component %q migration admission failed: %w", component.Manifest.ID, admissionErr)
		}
		if runErr != nil {
			joined = errors.Join(joined, runErr)
		}
		if !applied {
			continue
		}
		if err := componentmigrations.RecordApplied(db, component.Manifest); err != nil {
			joined = errors.Join(joined, fmt.Errorf("component %q migration journal failed: %w", component.Manifest.ID, err))
		}
	}
	return joined
}

func (s *Supervisor) DropData(ctx context.Context, componentID string) error {
	if s == nil {
		return nil
	}
	if err := manifest.ValidateID(componentID); err != nil {
		return err
	}
	component, ok := registry.ComponentByID(componentID)
	if !ok {
		return fmt.Errorf("component %q is not available in this binary", componentID)
	}

	var joined error
	dropper, canDrop := component.Lifecycle.(lifecycle.DataDropper)
	if component.Manifest.Database.Declared() && !canDrop && component.Durable == nil {
		return fmt.Errorf("component %q declares durable data but has no data-drop lifecycle", componentID)
	}
	if component.Durable != nil {
		if err := hostlifecycle.CallLifecycle(component.Manifest.ID, "drop data", func() error { return component.Durable.DropData(ctx) }); err != nil {
			return err
		}
	} else if canDrop {
		if err := hostlifecycle.CallLifecycle(component.Manifest.ID, "drop data", func() error {
			return dropper.DropData(ctx, lifecycle.Context{Host: s.host})
		}); err != nil {
			return err
		}
	}
	if db := dbsqlite.DB(); db != nil {
		if err := componentmigrations.DeleteRecords(db, componentID); err != nil {
			joined = errors.Join(joined, fmt.Errorf("component %q migration journal cleanup failed: %w", componentID, err))
		}
	}
	return joined
}

func (s *Supervisor) Start(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return s.Reconcile(ctx)
}

// ComponentStarted reads this supervisor's observation without re-entering the
// settings database. Feature-specific readiness must still be checked separately.
func (s *Supervisor) ComponentStarted(id string) bool {
	if s == nil {
		return false
	}
	return s.lifecycle.ComponentStarted(id)
}

func (s *Supervisor) Reconcile(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return s.lifecycle.Reconcile(ctx, func() ([]hostlifecycle.Entry, error) {
		active, err := s.active()
		if err != nil {
			return nil, err
		}
		return s.lifecycleEntries(active), nil
	})
}

func (s *Supervisor) installed() ([]registry.Component, error) {
	if s.installedComponents == nil {
		return installedComponents()
	}
	return s.installedComponents()
}

func (s *Supervisor) active() ([]registry.Component, error) {
	if s.activeComponents == nil {
		return activeComponents()
	}
	return s.activeComponents()
}

func activeComponents() ([]registry.Component, error) {
	installed, err := installedComponents()
	if err != nil {
		return nil, err
	}
	available := make([]manifest.Manifest, 0, len(installed))
	for _, component := range installed {
		available = append(available, component.Manifest)
	}
	enabled, err := enabledstate.EnabledIDs(available)
	if err != nil {
		return nil, err
	}
	result := make([]registry.Component, 0, len(installed))
	for _, component := range installed {
		if _, ok := enabled[component.Manifest.ID]; ok {
			result = append(result, component)
		}
	}
	return result, nil
}

func installedComponents() ([]registry.Component, error) {
	installed, err := installstate.InstalledComponents()
	if err != nil {
		return nil, err
	}
	result := make([]registry.Component, 0, len(installed))
	for _, item := range installed {
		component, ok := registry.ComponentByID(item.ID)
		if !ok {
			return nil, fmt.Errorf("installed component owner %q is unavailable", item.ID)
		}
		if item.Delivery != "" && item.Delivery != component.Manifest.Delivery {
			return nil, fmt.Errorf("installed component %q delivery %q does not match binary delivery %q", item.ID, item.Delivery, component.Manifest.Delivery)
		}
		result = append(result, component)
	}
	return result, nil
}

func (s *Supervisor) Stop(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return s.lifecycle.Stop(ctx)
}
