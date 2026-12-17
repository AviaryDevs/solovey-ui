package coreinboundcontrol

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/AviaryDevs/solovey-backend/storage/model"
)

func vlessRealityInbound() model.Inbound {
	return model.Inbound{
		Id: 17, Type: "vless", Tag: "public-vless", TlsId: 3,
		Options: json.RawMessage(`{"listen":"0.0.0.0","listen_port":443}`),
		Tls: &model.Tls{Id: 3, Server: json.RawMessage(`{
			"enabled":true,
			"server_name":"example.com",
			"reality":{"enabled":true,"handshake":{"server":"127.0.0.1","server_port":8443},"private_key":"private-value","short_id":["00"]}
		}`)},
	}
}

func trojanInbound() model.Inbound {
	return model.Inbound{
		Id: 18, Type: "trojan", Tag: "public-trojan", TlsId: 4,
		Options: json.RawMessage(`{
			"listen":"::","listen_port":443,
			"fallback":{"server":"127.0.0.1","server_port":8080},
			"fallback_for_alpn":{"h2":{"server":"127.0.0.1","server_port":8081},"http/1.1":{"server":"127.0.0.1","server_port":8080}}
		}`),
		Tls: &model.Tls{Id: 4, Server: json.RawMessage(`{"enabled":true,"alpn":["http/1.1","h2"],"certificate":["certificate-secret"],"key":["key-secret"]}`)},
	}
}

func TestPanelSnapshotBindsStoredTLSAndTrustedBuild(t *testing.T) {
	vless := buildSnapshot(vlessRealityInbound(), 1, exactIdentity(true), nil)
	if vless.Listener.Network != "tcp" || vless.Listener.AddressFamily != "ipv4" || vless.Listener.Port != 443 ||
		!vless.TLS.Enabled || !vless.TLS.Reality.Enabled || vless.TLS.Reality.Handshake.Kind != "tcp_host_port" ||
		vless.Capability.Disposition != CapabilitySupportedNaturalFallback {
		t.Fatalf("VLESS snapshot = %#v", vless)
	}
	trojan := buildSnapshot(trojanInbound(), 1, exactIdentity(true), nil)
	if trojan.Listener.AddressFamily != "ipv6" || trojan.DefaultFallback.Kind != "tcp_host_port" || len(trojan.ALPNFallbacks) != 2 ||
		trojan.Capability.Disposition != CapabilitySupported || trojan.Capability.Variant != NativeFallbackTrojanDefaultALPNTCP {
		t.Fatalf("Trojan snapshot = %#v", trojan)
	}
}

func TestServiceExposesOnlyNarrowReadPrivateRoomAndFallbackMutationMethods(t *testing.T) {
	serviceType := reflect.TypeFor[*Service]()
	methods := make([]string, 0, serviceType.NumMethod())
	for index := 0; index < serviceType.NumMethod(); index++ {
		methods = append(methods, serviceType.Method(index).Name)
	}
	if !reflect.DeepEqual(methods, []string{
		"ApplyFallbackPatch", "FindCheckpoint", "Identity", "InspectCheckpoint", "ListSnapshots", "PrepareCheckpoint", "PreviewFallbackPatch",
		"ReleaseCheckpoint", "RestoreCheckpoint", "Snapshot", "UseCallRoom", "VerifyEffective",
	}) {
		t.Fatalf("service methods = %#v", methods)
	}
}
