//go:build !minimal && !without_zapret

package assembly

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/AviaryDevs/solovey-component-zapret/binding/tunprofile"
	entityoutbounds "github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"github.com/sagernet/sing-tun"
)

func projectInstalledZapretTUN(inbounds []json.RawMessage) (*zapretactivation.TUNRequest, error) {
	request, err := tunprofile.ProjectInstalled(inbounds, tun.WithGVisor)
	var rejection tunprofile.Rejection
	if errors.As(err, &rejection) {
		return nil, fmt.Errorf("%w: %w", entityoutbounds.ErrZapretPacketPathUnqualified, rejection)
	}
	if err != nil || request == nil {
		return nil, err
	}
	wire := zapretactivation.TUNRequest(*request)
	return &wire, nil
}
