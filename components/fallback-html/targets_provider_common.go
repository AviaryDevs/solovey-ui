//go:build !minimal

package fallbackhtml

import (
	"time"

	fallbackrepo "github.com/AviaryDevs/solovey-component-fallback-html/repository"
	feature "github.com/AviaryDevs/solovey-component-fallback-html/targets"
	componenthealth "github.com/AviaryDevs/solovey-ui/componenthost/health"
	fallbackservice "github.com/AviaryDevs/solovey-ui/components/fallback-html/service"
	"gorm.io/gorm"
)

// Panel supplies an admitted database generation, health registry, and the
// effective TLS observations of its selected runtime. The feature owns the
// provider, generation checks and reservation transitions.
func panelTargetProvider(db *gorm.DB, runtime *fallbackservice.Runtime, now func() time.Time) feature.Provider {
	facts := feature.Facts{Now: now}
	if runtime != nil {
		facts.Observer = feature.Observer{Runtime: runtime.Runtime, Health: componenthealth.Default}
		facts.VerifyServerName = runtime.TLSAcceptsServerName
	}
	return fallbackrepo.NewTargetProvider(db, facts)
}

func publicSiteResources(db *gorm.DB) feature.PublicSiteResources {
	return fallbackrepo.NewPublicSiteResources(db, fallbackservice.BackendHostFacts().CurrentWebTarget)
}
