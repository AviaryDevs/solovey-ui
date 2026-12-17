//go:build minimal || without_zapret

package outbounds

import (
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"gorm.io/gorm"
)

// Retained catalog data stays readable, but cannot authorize a binding in a
// profile that doesn't include the installed packet-path adapter.
func ZapretValidation(_ *gorm.DB, requests []zapretactivation.Request) (zapretactivation.Validation, error) {
	if len(requests) != 0 {
		return zapretactivation.Validation{}, ErrZapretPacketPathUnqualified
	}
	return zapretactivation.Validation{Bindings: requests}, nil
}
