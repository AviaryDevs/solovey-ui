package assembly

import (
	"encoding/json"
	"fmt"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	entityinbounds "github.com/AviaryDevs/solovey-ui/internal/entities/inbounds"
	entityoutbounds "github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"gorm.io/gorm"
)

func InstalledZapretTUNRequest(db *gorm.DB) (*zapretactivation.TUNRequest, error) {
	inbounds, err := configuredInbounds(db)
	if err != nil {
		return nil, err
	}
	return installedZapretTUNRequest(inbounds, true)
}

func ValidateUnboundZapretTUN(db *gorm.DB) error {
	inbounds, err := configuredInbounds(db)
	if err != nil {
		return err
	}
	_, err = installedZapretTUNRequest(inbounds, false)
	return err
}

func configuredInbounds(db *gorm.DB) ([]json.RawMessage, error) {
	return optionalSection(db, &model.Inbound{}, func() ([]json.RawMessage, error) {
		return entityinbounds.GetAllConfig(db, entityinbounds.StoredUsers{})
	})
}

func installedZapretTUNRequest(inbounds []json.RawMessage, bound bool) (*zapretactivation.TUNRequest, error) {
	if bound {
		return projectInstalledZapretTUN(inbounds)
	}
	return nil, rejectZapretTUNWithoutAuthority(inbounds, false)
}

// The broker's reserved interface must be denied even in builds where the
// optional feature and all its code are absent.
func rejectZapretTUNWithoutAuthority(inbounds []json.RawMessage, componentAbsent bool) error {
	for _, raw := range inbounds {
		var kind struct {
			Type      string
			Interface string `json:"interface_name"`
		}
		if err := json.Unmarshal(raw, &kind); err != nil {
			return err
		}
		if kind.Type != "tun" {
			continue
		}
		if componentAbsent {
			return entityoutbounds.ErrZapretPacketPathUnqualified
		}
		if kind.Interface == zapretactivation.TUNInterface {
			return fmt.Errorf("%w: remove the broker-managed TUN inbound before switching the last Zapret binding OFF", entityoutbounds.ErrZapretPacketPathUnqualified)
		}
	}
	return nil
}
