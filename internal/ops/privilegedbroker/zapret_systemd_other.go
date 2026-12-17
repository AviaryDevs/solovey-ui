//go:build !linux || minimal || without_zapret

package privilegedbroker

func RunZapretEngineStop([]string) (bool, error) { return false, nil }
