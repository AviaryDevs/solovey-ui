package sessionidentity

import (
	"github.com/AviaryDevs/solovey-runtime/core/inboundidentity"
	"gorm.io/gorm"
)

// CaptureCoreBindings projects only the proven association into Core. The
// caller supplies the same database view that rendered the candidate.
func CaptureCoreBindings(db *gorm.DB, config []byte) ([]inboundidentity.Binding, error) {
	bindings, err := Capture(db, config)
	if err != nil || len(bindings) == 0 {
		return nil, err
	}
	result := make([]inboundidentity.Binding, len(bindings))
	for i, binding := range bindings {
		result[i] = inboundidentity.Binding{
			Inbound: binding.Inbound, Principal: binding.Principal, ClientID: binding.ClientID,
		}
	}
	return result, nil
}
