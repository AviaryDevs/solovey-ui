package entityinbounds

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/config/tlschecks"
	"github.com/AviaryDevs/solovey-runtime/subscriptions/clientconfig"
	dbschema "github.com/AviaryDevs/solovey-ui/database/schema"
	clientfacts "github.com/AviaryDevs/solovey-ui/internal/entities/inbounds/clientfacts"
	"github.com/AviaryDevs/solovey-ui/internal/entities/transportcredentials"
	"gorm.io/gorm"
)

// Fill Inbound's out_json
func FillOutboundJSON(i *model.Inbound, hostname string) error {
	return fillOutboundJSON(i, hostname, true)
}

func FillOutboundJSONFromDB(db *gorm.DB, i *model.Inbound, hostname string) error {
	legacy, err := dbschema.LegacyProjection(db)
	if err != nil {
		return err
	}
	return fillOutboundJSON(i, hostname, legacy)
}

// OutboundDeliveryCopy also derives templates for native rows created before
// their serializer was enabled. Published addresses stay the destination owner;
// an absent historical address is a repair requirement, never a guessed host.
func OutboundDeliveryCopy(db *gorm.DB, inbound *model.Inbound) (*model.Inbound, error) {
	copy, err := TransportDeliveryCopy(db, inbound)
	if err != nil || copy == nil {
		return copy, err
	}
	if copy.Type == "hysteria2" {
		_, realm, err := inboundRealmFields(copy.Options)
		if err != nil {
			return nil, err
		}
		if realm != nil {
			if err := FillOutboundJSONFromDB(db, copy, ""); err != nil {
				return nil, err
			}
			return realmOutboundDeliveryCopy(db, copy, realm)
		}
	}
	if (copy.Type != "mieru" && copy.Type != "trusttunnel" && copy.Type != "sudoku" && copy.Type != "ssh") || !clientfacts.CanDeliver(copy.Type, "json") {
		return copy, nil
	}
	var template map[string]any
	if len(bytes.TrimSpace(copy.OutJson)) != 0 && json.Unmarshal(copy.OutJson, &template) != nil {
		return nil, errors.New("CLIENT_DELIVERY_TEMPLATE_INVALID")
	}
	if len(template) == 0 {
		var addresses []map[string]any
		if json.Unmarshal(copy.Addrs, &addresses) != nil || len(addresses) == 0 {
			return nil, errors.New("CLIENT_PUBLIC_ADDRESS_REQUIRED")
		}
		if err := FillOutboundJSONFromDB(db, copy, ""); err != nil {
			return nil, err
		}
	}
	if copy.Type == "ssh" {
		keys, err := sshPublicHostKeys(db, copy)
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(copy.OutJson, &template) != nil {
			return nil, errors.New("CLIENT_DELIVERY_TEMPLATE_INVALID")
		}
		template["host_key"] = keys
		copy.OutJson, err = json.Marshal(template)
		if err != nil {
			return nil, err
		}
	}
	return copy, nil
}

func fillOutboundJSON(i *model.Inbound, hostname string, legacy bool) error {
	input := clientconfig.Template{
		Type: i.Type, Tag: i.Tag, Hostname: hostname, Options: i.Options,
		Previous: i.OutJson, HasTLS: i.TlsId > 0, Legacy: legacy,
	}
	if i.Tls != nil {
		input.TLS = &tlschecks.ClientTLS{Server: i.Tls.Server, Client: i.Tls.Client}
	}
	raw, err := clientconfig.BuildOutboundTemplate(input)
	if err != nil || raw == nil {
		return err
	}
	i.OutJson, err = transportcredentials.Mask("inbounds", i.Id, raw)
	return err
}
