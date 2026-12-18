package local

import (
	"encoding/json"
	"strconv"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-host/subscriptions/canonical"
	"github.com/AviaryDevs/solovey-runtime/subscriptions/clientconfig"
	"github.com/AviaryDevs/solovey-ui/internal/entities/inbounds/clientfacts"
	entitytls "github.com/AviaryDevs/solovey-ui/internal/entities/tls"
	"github.com/AviaryDevs/solovey-ui/util/secretbox"
)

type OutboundSet = clientconfig.OutboundSet

func BuildInboundOutbounds(clientConfig json.RawMessage, inbounds []*model.Inbound) (*OutboundSet, error) {
	rows := make([]clientconfig.Inbound, 0, len(inbounds))
	for _, inbound := range inbounds {
		if inbound == nil {
			continue
		}
		rows = append(rows, clientconfig.Inbound{
			Type: inbound.Type, CredentialID: strconv.FormatUint(uint64(inbound.Id), 10),
			Options: inbound.Options, OutJson: inbound.OutJson, Addrs: inbound.Addrs,
			HasTLS: inbound.TlsId > 0, Certificate: entitytls.PublicLeafReader(inbound.Tls),
		})
	}
	return clientconfig.BuildInboundOutbounds(clientConfig, rows, clientconfig.DeliveryPolicy{
		CanDeliverJSON:   func(kind string) bool { return clientfacts.CanDeliver(kind, "json") },
		AcceptCredential: func(value string) bool { return !secretbox.IsEncrypted(value) },
		AdmitTLS:         entitytls.PanelTLSAdmission,
	})
}

func AppendExternalLinkOutbounds(set *OutboundSet, links []string) {
	clientconfig.AppendExternalLinkOutbounds(set, links)
}

// PrependDefaultJSONOutbounds selects the Panel publisher's default client
// groups and probe URL. No shared formatter adds these unless requested.
func PrependDefaultJSONOutbounds(set *OutboundSet) {
	if set == nil {
		return
	}
	set.Outbounds, set.Tags = canonical.NamedOutbounds(set.Outbounds, "proxy", "auto", "direct")
	tags := append([]string(nil), set.Tags...)
	defaultOutbounds := []map[string]interface{}{
		{
			"outbounds": append([]string{"auto", "direct"}, tags...),
			"tag":       "proxy",
			"type":      "selector",
		},
		{
			"tag":       "auto",
			"type":      "urltest",
			"outbounds": tags,
			"url":       "http://www.gstatic.com/generate_204",
			"interval":  "10m",
			"tolerance": 50,
		},
		{
			"type": "direct",
			"tag":  "direct",
		},
	}
	set.Outbounds = append(defaultOutbounds, set.Outbounds...)
}
