// Package bind connects the shared TCP listener to Panel diagnostics.
package bind

import (
	"github.com/AviaryDevs/solovey-platform/network/listen"
	"github.com/AviaryDevs/solovey-ui/logger"
)

func ListenWithFallbackResult(addr, host, port string) (listen.ListenResult, error) {
	return listen.TCPWithLoopbackFallback(addr, host, port, func(requested string, cause error, fallback string) {
		logger.Warningf(
			"could not bind on %s (%v); falling back to loopback %s. Update the listen address from the UI to silence this warning.",
			requested, cause, fallback,
		)
	})
}
