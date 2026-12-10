// Package provider binds the Panel's immutable build pins to shared source
// observation. Release and artifact trust remain separate from this catalog.
package provider

import (
	_ "embed"
	"runtime/debug"

	shared "github.com/AviaryDevs/solovey-runtime/core/provider"
)

const (
	Schema       = shared.Schema
	EngineModule = shared.EngineModule
	Verified     = shared.Verified
	Unknown      = shared.Unknown
)

type Source = shared.Source
type Identity = shared.Identity

//go:embed pins.json
var pinsJSON []byte

var catalog = func() *shared.Catalog {
	value, err := shared.NewCatalog(pinsJSON)
	if err != nil {
		panic("invalid embedded Panel provider pins")
	}
	return value
}()

func RuntimeCatalog() *shared.Catalog            { return catalog }
func DefaultID() string                          { return catalog.DefaultID() }
func Current() Identity                          { return catalog.Current() }
func SourceIdentityVerified(value Identity) bool { return catalog.SourceIdentityVerified(value) }
func MatchesProductBuildPin(value Identity) bool { return catalog.MatchesBuildPin(value) }
func RequiredProviderName(tags string) string    { return catalog.RequiredProviderName(tags) }
func Resolve(info *debug.BuildInfo) Identity     { return catalog.Resolve(info) }

func ResolveModule(path, version, sum string) Identity {
	return catalog.ResolveModule(path, version, sum)
}

func ModuleSourceMatches(info *debug.BuildInfo, source Source) bool {
	return shared.ModuleSourceMatches(info, source)
}
