package state

import canonical "github.com/AviaryDevs/solovey-host/componenthost"

// The Panel inventory and supervisor share the same process-local observation store.
var lifecycleResults canonical.LifecycleObservations

type LifecycleObservation = canonical.LifecycleObservation

func NewLifecyclePublisher() canonical.LifecyclePublisher { return lifecycleResults.NewPublisher() }

func LifecycleForComponent(id string, installed, availableInBinary bool) LifecycleObservation {
	return lifecycleResults.Describe(id, installed, availableInBinary)
}
