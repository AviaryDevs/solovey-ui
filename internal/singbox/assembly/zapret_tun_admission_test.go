package assembly

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	entityoutbounds "github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
)

func TestZapretTUNNoInstalledAuthority(t *testing.T) {
	ordinary := json.RawMessage(`{"type":"tun","tag":"another","interface_name":"normal-tun"}`)
	reserved := json.RawMessage(`{"type":"tun","tag":"ingress","interface_name":"svzap-tun0"}`)
	if request, err := installedZapretTUNRequest([]json.RawMessage{ordinary}, false); request != nil || err != nil {
		t.Fatalf("unbound ordinary TUN changed: %v, %v", request, err)
	}
	if request, err := installedZapretTUNRequest([]json.RawMessage{reserved}, false); request != nil ||
		!errors.Is(err, entityoutbounds.ErrZapretPacketPathUnqualified) || !strings.Contains(err.Error(), "before switching the last Zapret binding OFF") {
		t.Fatalf("unbound reserved TUN was not rejected: %v, %v", request, err)
	}
}
