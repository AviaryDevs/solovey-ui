package capabilities

import (
	"github.com/AviaryDevs/solovey-runtime/config/entityprojection"
)

type Interface = entityprojection.Interface
type Resolve1NameState = entityprojection.Resolve1NameState
type Environment = entityprojection.Environment

const (
	Resolve1NameUnknown        = entityprojection.Resolve1NameUnknown
	Resolve1NameUnclaimed      = entityprojection.Resolve1NameUnclaimed
	Resolve1NameCurrentProcess = entityprojection.Resolve1NameCurrentProcess
	Resolve1NameOtherProcess   = entityprojection.Resolve1NameOtherProcess
)

func optionalEligibility(value *bool, legacy bool) bool {
	if value == nil {
		return legacy
	}
	return *value
}

func ObserveEnvironment() Environment { return entityprojection.ObserveEnvironment() }
