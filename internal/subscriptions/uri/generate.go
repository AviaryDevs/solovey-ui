package uri

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/config/tlschecks"
	shared "github.com/AviaryDevs/solovey-runtime/subscriptions/uri"
	"github.com/AviaryDevs/solovey-ui/internal/entities/inbounds/clientfacts"
)

// SupportedInboundTypes is the portable URI schema, independent of this
// server's build. Delivery selection uses EligibleInboundTypes instead.
var SupportedInboundTypes = clientfacts.URITypes(false)

func EligibleInboundTypes() []string { return clientfacts.URITypes(true) }

func Generate(clientConfig json.RawMessage, i *model.Inbound, hostname string) ([]string, error) {
	if i == nil {
		return nil, errors.New("subscription inbound is required")
	}
	inbound, err := i.MarshalFull()
	if err != nil {
		return nil, fmt.Errorf("encode subscription inbound: %w", err)
	}
	input := shared.Delivery{
		Type: i.Type, Tag: i.Tag, Hostname: hostname, CredentialID: strconv.FormatUint(uint64(i.Id), 10),
		Inbound: *inbound, Addresses: i.Addrs, HasTLS: i.TlsId > 0,
	}
	if i.Tls != nil {
		input.TLS = &tlschecks.ClientTLS{Server: i.Tls.Server, Client: i.Tls.Client}
	}
	return shared.GenerateForDelivery(clientConfig, input)
}

func ValidateAddresses(raw json.RawMessage) error { return shared.ValidateAddresses(raw) }
