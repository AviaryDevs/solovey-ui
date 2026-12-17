//go:build !linux || minimal || without_zapret

package privilegedbroker

func ManagedZapretColdStart() bool { return false }
