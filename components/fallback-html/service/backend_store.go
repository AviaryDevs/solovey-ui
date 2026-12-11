//go:build !minimal

package service

import (
	fallbackrepo "github.com/AviaryDevs/solovey-component-fallback-html/repository"
	"gorm.io/gorm"
)

func backendStoreFor(db *gorm.DB, runtimes ...*Runtime) Store {
	runtime := DefaultRuntime
	if len(runtimes) > 0 && runtimes[0] != nil {
		runtime = runtimes[0]
	}
	return fallbackrepo.New(db, runtime.prepareHTTPBindingAt, (backendContent{}).ReadPublishFile)
}
