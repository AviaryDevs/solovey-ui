// Package panelcore connects the common Core to Panel-owned integrations.
package panelcore

import (
	"github.com/AviaryDevs/solovey-runtime/core/logging"
	"github.com/AviaryDevs/solovey-runtime/core/runtime"
	"github.com/AviaryDevs/solovey-runtime/core/tracker"
	"github.com/AviaryDevs/solovey-ui/core/provider"
	"github.com/AviaryDevs/solovey-ui/internal/entities/ssmcache"
	"github.com/AviaryDevs/solovey-ui/logger"
	"github.com/sagernet/sing-box/log"
)

func New(observer tracker.IPObserver) *runtime.Core {
	return runtime.NewCoreWithOptions(runtime.CoreOptions{
		IPObserver:      observer,
		LogSink:         logging.SinkFunc(writeLog),
		SSMCacheRoot:    ssmcache.Root(),
		ProviderCatalog: provider.RuntimeCatalog(),
	})
}

func writeLog(level log.Level, tag, message string) {
	switch level {
	case log.LevelInfo:
		logger.CoreInfo(tag, message)
	case log.LevelWarn:
		logger.CoreWarning(tag, message)
	case log.LevelError:
		logger.CoreError(tag, message)
	case log.LevelPanic, log.LevelFatal:
		// Do not invoke the host process's fatal logger.
	default:
		logger.CoreDebug(tag, message)
	}
}
