package outbounds

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-host/network/intent"
	"github.com/AviaryDevs/solovey-runtime/core/registry"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	C "github.com/sagernet/sing-box/constant"
)

func TestZapretSnellSaveKeepsBindingOutsideNativeSchema(t *testing.T) {
	for _, tc := range []struct {
		name, attachment, extra, wantError string
		quiesce                            bool
	}{
		{"off", `{"outboundRef":"snell-proxy","enabled":false,"strategyRef":"proof"}`, `,"detour":"underlay"`, "", false},
		{"on", `{"outboundRef":"snell-proxy","enabled":true,"strategyRef":"proof"}`, "", "", true},
		{"bad-native", `{"outboundRef":"snell-proxy","enabled":true,"strategyRef":"proof"}`, `,"obfs_mode":"http"`, "SNELL_OPTIONS_INVALID", false},
		{"bad-binding", `{"outboundRef":"other","enabled":true,"strategyRef":"proof"}`, "", "binding identity does not match the outbound", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newFailoverDB(t)
			if err := db.AutoMigrate(&model.Endpoint{}, &model.Service{}, &model.Setting{}); err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.Outbound{Tag: "underlay", Type: "direct", Options: json.RawMessage(`{}`)}).Error; err != nil {
				t.Fatal(err)
			}
			data := json.RawMessage(`{"type":"snell","tag":"snell-proxy","version":6,"psk":"fixture-psk-12","server":"203.0.113.2","server_port":19083,"zapret":` + tc.attachment + tc.extra + `}`)
			if tc.quiesce {
				if _, err := Save(db, "new", data); !errors.Is(err, ErrZapretPacketPathUnqualified) {
					t.Fatalf("unqualified save accepted or wrong error: %v", err)
				}
			}
			change, err := SaveForCoreLifecycle(db, "new", data)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("expected %s, got %v", tc.wantError, err)
				}
				return
			}
			if err != nil || change.QuiesceCore != tc.quiesce {
				t.Fatalf("change = %+v, err = %v", change, err)
			}
			var saved model.Outbound
			if err := db.Where("tag = ?", "snell-proxy").First(&saved).Error; err != nil {
				t.Fatal(err)
			}
			fields, binding, err := zapretOptions(saved)
			if err != nil || binding == nil || binding.Enabled != tc.quiesce || binding.StrategyRef != "proof" {
				t.Fatalf("stored binding = %+v, err = %v", binding, err)
			}
			if !tc.quiesce && string(fields["detour"]) != `"underlay"` {
				t.Fatalf("OFF lost the native detour: %s", fields["detour"])
			}
		})
	}
}

// Exercise the Panel attachment, denial, and grant projection around the native transport owner.
func TestZapretOuterSocketProjection(t *testing.T) {
	domainTCP := func(kind string) zapretactivation.OuterSocket {
		return zapretactivation.OuterSocket{Kind: kind, Port: 443, Network: zapretactivation.OuterTCP}
	}
	for _, tc := range []struct {
		name, kind, fields string
		want               zapretactivation.OuterSocket
		deny               string
	}{
		{"http-ipv4", "http", `"server":"198.18.0.2","server_port":3128`, zapretactivation.OuterSocket{Kind: "http", Port: 3128, Family: zapretactivation.FamilyIPv4}, ""},
		{"http-detour", "http", `"server":"198.18.0.2","server_port":3128,"detour":"group"`, zapretactivation.OuterSocket{}, "owns egress selection"},
		{"http-detour-alias", "http", `"server":"198.18.0.2","server_port":3128,"Detour":"other"`, zapretactivation.OuterSocket{}, "ZAPRET_BINDING_INVALID"},
		{"naive-detoured", "naive", `"server":"198.18.0.2","server_port":8443,"detour":"underlay"`, zapretactivation.OuterSocket{}, "owns egress selection"},
		{"snell-detoured", "snell", `"server":"proxy.example","server_port":443,"detour":"underlay"`, zapretactivation.OuterSocket{}, "owns egress selection"},
		{"group", "selector", `"outbounds":["member"]`, zapretactivation.OuterSocket{}, "no shared dial path"},
		{"hysteria-hop", "hysteria2", `"server":"198.18.0.2","server_ports":["444:445","443:444","65535:"]`, zapretactivation.OuterSocket{Kind: "hysteria2", Family: zapretactivation.FamilyIPv4,
			PortRanges: []intent.PortInterval{{First: 443, Last: 445}, {First: 65535, Last: 65535}}}, ""},
		{"vless-xhttp-download-shared", "vless", `"server":"proxy.example","server_port":443,"transport":{"type":"xhttp","download":{"server":"proxy.example","server_port":443,"path":"/download","tls":{"enabled":true,"alpn":"h2"}}},"tls":{"enabled":true,"alpn":["http/1.1"]}`, domainTCP("vless"), ""},
		{"tuic-intermediate", "tuic", `"server":"proxy.example","server_port":443,"detour":"other"`, zapretactivation.OuterSocket{}, "owns egress selection"},
		{"shadowsocks-plugin-quic", "shadowsocks", `"server":"proxy.example","server_port":443,"plugin":"v2ray-plugin","plugin_opts":"tls;mo\\de=quic;mode=websocket"`, zapretactivation.OuterSocket{Kind: "shadowsocks", Port: 443, Network: zapretactivation.OuterUDP}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !C.WithQUIC && (tc.kind == C.TypeHysteria || tc.kind == C.TypeHysteria2 || tc.name == "tuic-ipv6" || tc.name == "trojan-quic") {
				t.Skip("requires the QUIC Core build")
			}
			row := model.Outbound{Tag: "outer", Type: tc.kind, Options: json.RawMessage(`{` + tc.fields + `,"zapret":{"outboundRef":"outer","enabled":true,"strategyRef":"proof"}}`)}
			input, enabled, err := zapretRequest(row)
			switch tc.kind {
			case "trusttunnel", "mieru", "sudoku":
				if !registry.Resolve("outbounds", tc.kind).Available() {
					tc.deny = "requires Shtorm Extended"
				}
			case "naive":
				if tc.deny == "" && !registry.Resolve("outbounds", tc.kind).Available() {
					tc.deny = "requires a Core with native Cronet"
				}
			}
			if tc.name == "shadowsocks-plugin-quic" && !C.WithQUIC {
				tc.deny = "does not support the Shadowsocks QUIC plugin mode"
			}
			if strings.HasPrefix(tc.name, "vless-xhttp-") && !registry.ResolveTransport("xhttp").Available() {
				tc.deny = "XHTTP is unavailable in this Core build"
			}
			if tc.name == "vless-mkcp" && !registry.ResolveTransport("mkcp").Available() {
				tc.deny = "mKCP is unavailable in this Core build"
			}
			if tc.deny != "" {
				if err == nil || !strings.Contains(err.Error(), tc.deny) || enabled {
					t.Fatalf("unqualified path crossed the admission boundary: %+v, %v", input, err)
				}
				return
			}
			if err != nil || !enabled || !input.Outer.Equal(tc.want) || !input.Outer.Valid() {
				t.Fatalf("unexpected outer socket: %+v, enabled=%t, %v", input, enabled, err)
			}
			projected, err := projectZapretRuntime(row, false, zapretRouteDefaults{}, func(request zapretactivation.Request) (zapretactivation.Grant, error) {
				return zapretactivation.Grant{Request: request, StrategyRevision: strings.Repeat("a", 64), Generation: strings.Repeat("b", 64)}, nil
			})
			if err != nil || strings.Contains(string(projected.Options), `"zapret"`) || !strings.Contains(string(projected.Options), `"protect_path"`) {
				t.Fatalf("runtime projection did not replace the attachment with admission: %s, %v", projected.Options, err)
			}
			var before, after map[string]json.RawMessage
			if err := json.Unmarshal(row.Options, &before); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(projected.Options, &after); err != nil {
				t.Fatal(err)
			}
			for key, value := range before {
				if key != "zapret" && string(after[key]) != string(value) {
					t.Errorf("native option %q changed: %s -> %s", key, value, after[key])
				}
			}
		})
	}
}

func TestZapretProxyOffPreservesOrdinaryDetour(t *testing.T) {
	for _, kind := range []string{"http", "vless", "tuic", "socks", "shadowsocks", "snell", "naive"} {
		row := model.Outbound{Tag: "outer", Type: kind, Options: json.RawMessage(`{"server":"proxy.example","server_port":443,"detour":"group","zapret":{"outboundRef":"outer","enabled":false,"strategyRef":"proof"}}`)}
		projected, err := projectZapretOutbound(row)
		if err != nil || string(projected.Options) != `{"detour":"group","server":"proxy.example","server_port":443}` {
			t.Fatalf("OFF did not preserve the %s native detour: %s, %v", kind, projected.Options, err)
		}
	}
}
