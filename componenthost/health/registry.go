// Package health keeps the Panel health binding and prior import path.
package health

import (
	"context"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/health"
)

type Status = canonical.Status

const (
	StatusOK                = canonical.StatusOK
	StatusDegraded          = canonical.StatusDegraded
	StatusMissingCapability = canonical.StatusMissingCapability
	DefaultTimeout          = canonical.DefaultTimeout
)

type Result = canonical.Result
type Checker = canonical.Checker
type Matcher = canonical.Matcher
type Registry = canonical.Registry

// Default shares the canonical registry with direct Host consumers.
var Default = canonical.Default

func NewRegistry() *Registry                              { return canonical.NewRegistry() }
func Register(checker Checker) (func(), error)            { return canonical.Register(checker) }
func Check(ctx context.Context, resourceID string) Result { return canonical.Check(ctx, resourceID) }
