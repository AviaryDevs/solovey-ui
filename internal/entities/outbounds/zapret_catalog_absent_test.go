//go:build minimal || without_zapret

package outbounds

import (
	"errors"
	"testing"

	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

func TestZapretValidationRejectsAbsentComponent(t *testing.T) {
	if result, err := ZapretValidation(nil, nil); err != nil || len(result.Bindings) != 0 {
		t.Fatalf("unbound configuration should not require Zapret: %+v, %v", result, err)
	}
	result, err := ZapretValidation(nil, []zapretactivation.Request{{OutboundRef: "direct", StrategyRef: "local"}})
	if !errors.Is(err, ErrZapretPacketPathUnqualified) || len(result.Bindings) != 0 || result.AllowsManagedLocalDirect() {
		t.Fatalf("absent component authorized a retained binding: %+v, %v", result, err)
	}
}
