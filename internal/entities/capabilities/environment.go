package capabilities

import (
	"github.com/AviaryDevs/solovey-platform/dnsevidence"
	"github.com/AviaryDevs/solovey-runtime/core/registry"
)

type Interface = dnsevidence.Interface
type Resolve1NameState = dnsevidence.Resolve1NameState
type Environment = dnsevidence.Environment

const (
	Resolve1NameUnknown        = dnsevidence.Resolve1NameUnknown
	Resolve1NameUnclaimed      = dnsevidence.Resolve1NameUnclaimed
	Resolve1NameCurrentProcess = dnsevidence.Resolve1NameCurrentProcess
	Resolve1NameOtherProcess   = dnsevidence.Resolve1NameOtherProcess
)

func environmentEligibility(dependency string, e Environment) (bool, bool, string) {
	switch dependency {
	case "":
		return true, true, ""
	case registry.DependencyMulticast:
		if !e.InterfacesAvailable {
			return false, false, "DNS_INTERFACE_OBSERVATION_UNAVAILABLE"
		}
		if len(e.MulticastNames()) == 0 {
			return false, false, "DNS_MDNS_NO_USABLE_INTERFACE"
		}
		return true, true, ""
	case registry.DependencyResolve1:
		if !e.SystemBusAvailable {
			return false, false, "DNS_RESOLVED_SYSTEM_BUS_UNAVAILABLE"
		}
		switch e.Resolve1Name {
		case Resolve1NameUnclaimed, Resolve1NameCurrentProcess:
			return true, true, ""
		case Resolve1NameOtherProcess:
			return false, true, "DNS_RESOLVED_BUS_NAME_OCCUPIED"
		default:
			return false, true, "DNS_RESOLVED_BUS_NAME_UNKNOWN"
		}
	default:
		return false, false, "RUNTIME_DEPENDENCY_UNKNOWN"
	}
}

func optionalEligibility(value *bool, legacy bool) bool {
	if value == nil {
		return legacy
	}
	return *value
}

func ObserveEnvironment() Environment { return dnsevidence.ObserveEnvironment() }
