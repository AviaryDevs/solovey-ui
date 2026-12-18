//go:build minimal || without_zapret

package service

import (
	"github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

func packInstalledZapretLists(zapretactivation.Validation) (zapretactivation.Validation, error) {
	return zapretactivation.Validation{}, outbounds.ErrZapretPacketPathUnqualified
}
