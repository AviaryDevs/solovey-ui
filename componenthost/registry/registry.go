package registry

import (
	"fmt"
	"sort"
	"sync"

	"github.com/AviaryDevs/solovey-backend/actions"
	"github.com/AviaryDevs/solovey-backend/storage/durableowner"
	canonical "github.com/AviaryDevs/solovey-host/componenthost"
	"github.com/AviaryDevs/solovey-ui/componenthost"
	"github.com/AviaryDevs/solovey-ui/componenthost/lifecycle"
	"github.com/AviaryDevs/solovey-ui/internal/components/manifest"

	"github.com/gin-gonic/gin"
)

type Component struct {
	Manifest      manifest.Manifest
	Lifecycle     lifecycle.Lifecycle
	PortLifecycle lifecycle.PortLifecycle
	Durable       *durableowner.Binding
}

type APIRouteRegistrar func(*gin.RouterGroup, componenthost.APIDeps) error

type APIRoutes struct {
	ComponentID string
	Register    APIRouteRegistrar
}

var defaultRegistry = newRegistry()

type binding struct {
	lifecycle lifecycle.Lifecycle
	ports     lifecycle.PortLifecycle
	durable   *durableowner.Binding
}

type registry struct {
	catalog   canonical.Registry[binding]
	routesMu  sync.RWMutex
	apiRoutes []APIRoutes
}

func newRegistry() *registry { return &registry{} }

func Register(component Component) {
	hooks := durableowner.Hooks{Typed: component.Durable}
	if migrator, ok := component.Lifecycle.(lifecycle.StagedMigrator); ok {
		hooks.MigrateStaged = migrator.MigrateStaged
	}
	if rehearser, ok := component.Lifecycle.(lifecycle.RestoreRehearser); ok {
		hooks.RehearseRestore = rehearser.RehearseRestore
	}
	if exclusions, ok := component.Lifecycle.(lifecycle.BackupExclusions); ok {
		hooks.NonportableBackupTables = exclusions.NonportableBackupTables
	}
	defaultRegistry.registerWith(component, func(item manifest.Manifest) {
		durableowner.RegisterWithHooks(item, hooks)
	})
}

func RegisterAPIRoutes(componentID string, register APIRouteRegistrar) {
	defaultRegistry.registerLegacyAPIRoutes(componentID, register)
}

func (r *registry) registerLegacyAPIRoutes(componentID string, register APIRouteRegistrar) {
	component, ok := r.componentByID(componentID)
	if !ok || component.Manifest.HostAPI != nil {
		panic(fmt.Errorf("component %q must use its declared typed API boundary", componentID))
	}
	r.registerAPIRoutes(componentID, register)
}

// RegisterPortAPIRoutes binds only the manifest's declared request ports. Routes
// remain under the existing authenticated/CSRF-protected ComponentHost group.
func RegisterPortAPIRoutes(componentID string, register func(*gin.RouterGroup, componenthost.Ports) error) {
	defaultRegistry.registerPortAPIRoutes(componentID, register)
}

func (r *registry) registerPortAPIRoutes(componentID string, register func(*gin.RouterGroup, componenthost.Ports) error) {
	component, ok := r.componentByID(componentID)
	if !ok || component.Manifest.HostAPI == nil || register == nil {
		panic(fmt.Errorf("component %q typed API contract is required", componentID))
	}
	contract := *component.Manifest.HostAPI
	r.registerAPIRoutes(componentID, func(g *gin.RouterGroup, host componenthost.APIDeps) error {
		ports, err := host.BindAPI(contract)
		if err != nil {
			return err
		}
		return register(g, ports)
	})
}

func Components() []Component {
	return defaultRegistry.componentsList()
}

func ComponentByID(id string) (Component, bool) {
	return defaultRegistry.componentByID(id)
}

func ComponentsByID(ids []string) []Component {
	return defaultRegistry.componentsByID(ids)
}

func APIRouteRegistrarsByComponentIDs(ids map[string]struct{}) []APIRoutes {
	return defaultRegistry.apiRouteRegistrarsByComponentIDs(ids)
}

func (r *registry) register(component Component) {
	r.registerWith(component, nil)
}

func (r *registry) registerWith(component Component, admit func(manifest.Manifest)) {
	err := r.catalog.Register(component.Manifest, func(item manifest.Manifest) (binding, error) {
		component.Manifest = item
		for _, actionID := range component.Manifest.Actions {
			if !actions.ComponentAllowed(component.Manifest.ID, component.Manifest.Actions, actionID) {
				panic(fmt.Errorf("component %q action %q is not admitted", component.Manifest.ID, actionID))
			}
		}
		if component.PortLifecycle != nil {
			if component.Lifecycle != nil || component.Manifest.HostAPI == nil {
				panic(fmt.Errorf("component %q must declare one typed lifecycle contract", component.Manifest.ID))
			}
			var err error
			component.Lifecycle, err = lifecycle.BindPorts(component.Manifest, component.PortLifecycle)
			if err != nil {
				panic(fmt.Errorf("component %q: %w", component.Manifest.ID, err))
			}
		} else if component.Manifest.HostAPI != nil {
			panic(fmt.Errorf("component %q Host API requires typed lifecycle", component.Manifest.ID))
		}
		if component.Lifecycle == nil {
			panic(fmt.Errorf("component %q lifecycle is required", component.Manifest.ID))
		}
		if component.Durable != nil {
			if !component.Durable.Matches(component.Manifest) {
				panic("typed durable owner manifest mismatch")
			}
			_, migrate := component.Lifecycle.(lifecycle.Migrator)
			_, staged := component.Lifecycle.(lifecycle.StagedMigrator)
			_, restore := component.Lifecycle.(lifecycle.RestoreRehearser)
			_, inspect := component.Lifecycle.(lifecycle.DropAuthorityInspector)
			_, drop := component.Lifecycle.(lifecycle.DataDropper)
			_, backup := component.Lifecycle.(lifecycle.BackupExclusions)
			if migrate || staged || restore || inspect || drop || backup {
				panic("typed durable owner cannot also register legacy data hooks")
			}
		}
		if admit != nil {
			admit(item)
		}
		return binding{lifecycle: component.Lifecycle, ports: component.PortLifecycle, durable: component.Durable}, nil
	})
	if err != nil {
		panic(err)
	}
}

func (r *registry) registerAPIRoutes(componentID string, register APIRouteRegistrar) {
	if componentID == "" {
		panic("component route registrar id is required")
	}
	if register == nil {
		panic(fmt.Errorf("component %q API route registrar is required", componentID))
	}

	r.routesMu.Lock()
	defer r.routesMu.Unlock()
	if len(r.apiRoutes) >= canonical.MaxRegisteredComponents {
		panic("component API route registry capacity exceeded")
	}
	for _, current := range r.apiRoutes {
		if current.ComponentID == componentID {
			panic(fmt.Errorf("component %q API routes already registered", componentID))
		}
	}
	r.apiRoutes = append(r.apiRoutes, APIRoutes{
		ComponentID: componentID,
		Register:    register,
	})
}

func (r *registry) componentsList() []Component { return panelComponents(r.catalog.All()) }

func (r *registry) componentByID(id string) (Component, bool) {
	entry, ok := r.catalog.Lookup(id)
	return panelComponent(entry), ok
}

func (r *registry) componentsByID(ids []string) []Component {
	return panelComponents(r.catalog.ByID(ids))
}

func panelComponents(entries []canonical.Registration[binding]) []Component {
	out := make([]Component, 0, len(entries))
	for _, entry := range entries {
		out = append(out, panelComponent(entry))
	}
	return out
}

func panelComponent(entry canonical.Registration[binding]) Component {
	return Component{Manifest: entry.Manifest, Lifecycle: entry.Value.lifecycle, PortLifecycle: entry.Value.ports, Durable: entry.Value.durable}
}

func (r *registry) apiRouteRegistrarsByComponentIDs(ids map[string]struct{}) []APIRoutes {
	r.routesMu.RLock()
	defer r.routesMu.RUnlock()

	routes := make([]APIRoutes, 0, len(r.apiRoutes))
	for _, route := range r.apiRoutes {
		if _, ok := ids[route.ComponentID]; ok {
			routes = append(routes, route)
		}
	}
	sort.Slice(routes, func(i, j int) bool {
		return routes[i].ComponentID < routes[j].ComponentID
	})
	return routes
}
