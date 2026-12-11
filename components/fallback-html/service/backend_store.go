//go:build !minimal

package service

import (
	fallbackrepo "github.com/AviaryDevs/solovey-component-fallback-html/repository"
	fallbackdomain "github.com/AviaryDevs/solovey-ui/components/fallback-html/domain"
	coreservice "github.com/AviaryDevs/solovey-ui/service"
	"gorm.io/gorm"
)

func backendStoreFor(db *gorm.DB, runtimes ...*Runtime) Store {
	runtime := DefaultRuntime
	if len(runtimes) > 0 && runtimes[0] != nil {
		runtime = runtimes[0]
	}
	return fallbackrepo.New(db, runtime.prepareHTTPBindingAt, newFileContent().ReadPublishFile)
}

func (r *Runtime) prepareHTTPBindingAt(db *gorm.DB, siteID uint, revision string, targets []fallbackdomain.RuntimeTarget, generation uint64) (PublicationBinding, error) {
	return r.Runtime.PrepareStandaloneBinding(siteID, revision, targets, generation, func() (string, string, error) {
		return coreservice.ReadWebTLSFiles(db)
	})
}
