package hostsurface

import (
	"context"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/hostsurface"
)

type Provider = canonical.Provider
type Registry = canonical.Registry

// Default shares the canonical registry with direct Host consumers.
var Default = canonical.Default

func NewRegistry() *Registry                     { return canonical.NewRegistry() }
func Register(provider Provider) (func(), error) { return canonical.Register(provider) }
func Reconcile(ctx context.Context) Snapshot     { return canonical.Reconcile(ctx) }
func CurrentSnapshot() Snapshot                  { return canonical.CurrentSnapshot() }
