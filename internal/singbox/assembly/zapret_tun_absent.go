//go:build minimal || without_zapret

package assembly

import (
	"encoding/json"

	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

func projectInstalledZapretTUN(inbounds []json.RawMessage) (*zapretactivation.TUNRequest, error) {
	return nil, rejectZapretTUNWithoutAuthority(inbounds, true)
}
