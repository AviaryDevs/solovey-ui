// Package capabilities projects entity-owned identities over official build
// facts. It does not own persistence, option validation or runtime application.
package capabilities

import (
	entitytypes "github.com/AviaryDevs/solovey-backend/entityidentity"
	"github.com/AviaryDevs/solovey-runtime/config/entityprojection"
	"github.com/AviaryDevs/solovey-runtime/core/registry"
	coreprovider "github.com/AviaryDevs/solovey-ui/core/provider"
	"github.com/AviaryDevs/solovey-ui/internal/components/profile"
)

const Schema = "solovey-ui/entity-capabilities/v1"

type Fact = entityprojection.Fact

type Snapshot struct {
	WireGuardDevices    bool                  `json:"wireGuardDevices"`
	Schema              string                `json:"schema"`
	ComponentProfile    string                `json:"componentProfile"`
	Facts               []Fact                `json:"facts"`
	Provider            coreprovider.Identity `json:"provider"`
	MulticastInterfaces []string              `json:"multicastInterfaces,omitempty"`
}

func Resolve(category, panelType string) Fact {
	return Resolver().Resolve(category, panelType)
}

func ResolveWithEnvironment(category, panelType string, environment Environment) Fact {
	return Resolver().ResolveWithEnvironment(category, panelType, environment)
}

func ResolveResource(category, panelType string, options []byte) Fact {
	return Resolver().ResolveResource(category, panelType, options)
}

// Editor aliases belong to the Panel vocabulary, not to the Core registry.
func Resolver() entityprojection.Resolver {
	return entityprojection.Resolver{
		Identify: func(category, panelType string) entityprojection.Identity {
			runtimeType := entitytypes.RuntimeType(category, panelType)
			identity := entityprojection.Identity{RuntimeType: runtimeType,
				Hidden: entitytypes.IsRuntimeOnly(category, panelType) && runtimeType == panelType}
			for _, mapping := range entitytypes.Mappings() {
				if mapping.Type == panelType {
					identity.Known = true
					break
				}
			}
			return identity
		},
		RequiredProviderName: coreprovider.RequiredProviderName,
	}
}

func Current() Snapshot {
	return CurrentWithEnvironment(ObserveEnvironment())
}

func CurrentWithEnvironment(environment Environment) Snapshot {
	result := Snapshot{Schema: Schema, ComponentProfile: profile.Binary, Facts: []Fact{}, Provider: coreprovider.Current(), MulticastInterfaces: environment.MulticastNames(), WireGuardDevices: registry.WireGuardDeviceManagementAvailable()}
	for _, fact := range registry.Facts() {
		if entitytypes.IsRuntimeOnly(fact.Category, fact.Type) {
			continue
		}
		result.Facts = append(result.Facts, ResolveWithEnvironment(fact.Category, fact.Type, environment))
	}
	for _, mapping := range entitytypes.Mappings() {
		result.Facts = append(result.Facts, ResolveWithEnvironment(mapping.Category, mapping.Type, environment))
	}
	return result
}

// Resolve interprets a captured target snapshot at the same semantic owner as
// the live resolver. Missing or contradictory target facts fail closed.
func (s Snapshot) Resolve(category, panelType string) Fact {
	result := Fact{Fact: registry.Fact{Category: category, Type: panelType, Reason: "UNKNOWN_ENTITY_TYPE"}, RuntimeType: entitytypes.RuntimeType(category, panelType)}
	if s.Schema != Schema {
		result.Reason = "CAPABILITY_SNAPSHOT_UNAVAILABLE"
		return result
	}
	identity := ResolveWithEnvironment(category, panelType, Environment{})
	if !identity.ContextSupported {
		result.Known = identity.Known
		result.Reason = identity.Reason
		return result
	}
	for _, fact := range s.Facts {
		if fact.Category == category && fact.Type == panelType {
			result = fact
			result.RuntimeEligible = copyEligibility(fact.RuntimeEligible)
			result.PlatformDependencyAvailable = copyEligibility(fact.PlatformDependencyAvailable)
			legacy := identity.RuntimeDependency == ""
			result.Available = fact.Known && fact.ContextSupported && fact.Registered && fact.Compiled && fact.SupportedByProduct && fact.Available && fact.RuntimeType == entitytypes.RuntimeType(category, panelType) && fact.RuntimeDependency == identity.RuntimeDependency && optionalEligibility(fact.RuntimeEligible, legacy) && optionalEligibility(fact.PlatformDependencyAvailable, legacy)
			if !result.Available && result.Reason == "" {
				result.Reason = "CAPABILITY_SNAPSHOT_UNAVAILABLE"
			}
			return result
		}
		if fact.Type == panelType {
			result.Known = true
		}
	}
	if result.Known {
		result.Reason = "KNOWN_BUT_UNSUPPORTED_ENTITY_CONTEXT"
	}
	return result
}

func copyEligibility(value *bool) *bool {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
