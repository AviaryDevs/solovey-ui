//go:build !minimal && !without_zapret

package assembly

import (
	"encoding/json"
	"errors"
	"runtime"
	"testing"

	"github.com/AviaryDevs/solovey-component-zapret/binding/tunprofile"
	entityoutbounds "github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
)

func TestZapretTUNSelectedOwnerBinding(t *testing.T) {
	const candidate = `{"type":"tun","tag":"ingress","interface_name":"svzap-tun0","address":["192.0.2.1/30"],"mtu":1500,"stack":"system","dns_mode":"disabled"}`
	request, err := installedZapretTUNRequest([]json.RawMessage{json.RawMessage(candidate)}, true)
	if runtime.GOOS == "linux" {
		if err != nil || request == nil || request.Tag != "ingress" || request.Address.String() != "192.0.2.1/30" || request.Stack != "system" || request.MTU != 1500 {
			t.Fatalf("wire candidate lost the owner's projection: %+v (%v)", request, err)
		}
		return
	}
	var rejection tunprofile.Rejection
	if request != nil || !errors.Is(err, entityoutbounds.ErrZapretPacketPathUnqualified) || !errors.As(err, &rejection) {
		t.Fatalf("selected TUN binding lost the platform denial or owner reason: %+v (%v)", request, err)
	}
}
