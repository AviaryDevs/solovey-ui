package uri

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/AviaryDevs/solovey-backend/storage/model"
)

func TestInboundLinkAdapterUsesStoredTLSAndDefaultAddress(t *testing.T) {
	inbound := &model.Inbound{
		Type: "trojan", Tag: "stored-tag", TlsId: 1,
		Options: json.RawMessage(`{"listen_port":8443}`),
		Tls:     &model.Tls{Server: json.RawMessage(`{"enabled":true,"server_name":"sni.example"}`), Client: json.RawMessage(`{}`)},
	}
	links, err := Generate(json.RawMessage(`{"trojan":{"password":"fixture"}}`), inbound, "public.example")
	if err != nil || len(links) != 1 {
		t.Fatalf("stored inbound adapter returned %d links: %v", len(links), err)
	}
	link, err := url.Parse(links[0])
	if err != nil || link.Host != "public.example:8443" || link.Fragment != "stored-tag" || link.Query().Get("sni") != "sni.example" {
		t.Fatal("adapter did not project the selected TLS row, tag and public address")
	}
}
