package publicsurface

import canonical "github.com/AviaryDevs/solovey-host/componenthost/publicsurface"

type Observation = canonical.Observation
type Subscription = canonical.Subscription

func SubscribeObservations(buffer int) (*Subscription, func(), error) {
	return canonical.SubscribeObservations(buffer)
}

func EmitObservation(value Observation) (int, int) { return canonical.EmitObservation(value) }
func ObservationSubscribers() int                  { return canonical.ObservationSubscribers() }
