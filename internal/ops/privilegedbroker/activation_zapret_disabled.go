//go:build !linux || minimal || without_zapret

package privilegedbroker

const zapretDenyActivationEnabled = false

type zapretDenyIdentity struct{}
