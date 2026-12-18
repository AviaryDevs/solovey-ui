package endpoints

import (
	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/subscriptions/clientconfig"
	"gorm.io/gorm"
)

var ErrPeerConfigUnavailable = clientconfig.ErrPeerConfigUnavailable

type PeerConfig = clientconfig.PeerConfig

// PeerConfigs is an explicit private delivery operation over one canonical row.
// It also works for preserved desired state: export does not activate a runtime.
func PeerConfigs(db *gorm.DB, id uint, host string) ([]PeerConfig, error) {
	if db == nil || id == 0 || !clientconfig.ValidPeerHost(host) {
		return nil, ErrPeerConfigUnavailable
	}
	var result []PeerConfig
	err := db.Transaction(func(tx *gorm.DB) error {
		var endpoint model.Endpoint
		if tx.First(&endpoint, id).Error != nil || endpoint.Type != "wireguard" || len(endpoint.Options)+len(endpoint.Ext) > 1<<20 {
			return ErrPeerConfigUnavailable
		}
		raw, err := marshalEndpointCredentials(tx, endpoint, "endpoint-peer-config")
		if err != nil {
			return ErrPeerConfigUnavailable
		}
		defer clear(raw)
		result, err = clientconfig.RenderPeerConfigs(raw, endpoint.Ext, host)
		return err
	})
	if err != nil {
		return nil, ErrPeerConfigUnavailable
	}
	return result, nil
}
