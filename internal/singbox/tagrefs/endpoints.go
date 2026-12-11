package tagrefs

import (
	"github.com/AviaryDevs/solovey-backend/storage/model"
	runtimerefs "github.com/AviaryDevs/solovey-runtime/config/tagrefs"
	"gorm.io/gorm"
)

// Endpoint uses the shared outbound namespace but has an owner-local lifetime
// distinction: pinned sing-box's default outbound retains an endpoint pointer,
// and EndpointManager replacement does not rebind that pointer.
func Endpoint(tx *gorm.DB, tag string, excludeID uint) ([]runtimerefs.TagReference, error) {
	refs, err := Outbound(tx, tag, 0, excludeID)
	if err != nil {
		return nil, err
	}
	var services []model.Service
	if err := tx.Model(&model.Service{}).Select("id", "type", "tag", "options").Find(&services).Error; err != nil {
		return nil, err
	}
	refs = append(refs, runtimerefs.ScanServiceEndpointReferences(projectServices(services), tag)...)
	base, err := configBlobFrom(tx)
	if err != nil {
		return nil, err
	}
	additional, err := runtimerefs.ScanBaseReferences(base, "endpoints", tag)
	if err != nil {
		return nil, err
	}
	return runtimerefs.MarkEndpointReferences(append(refs, additional...)), nil
}
