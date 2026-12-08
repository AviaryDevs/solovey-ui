//go:build !linux || minimal

package privilegedbroker

func ManagedZapretColdStart() bool { return false }
