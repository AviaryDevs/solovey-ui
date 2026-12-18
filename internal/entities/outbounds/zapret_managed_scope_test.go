//go:build !minimal && !without_zapret

package outbounds

import (
	"encoding/json"
	"testing"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

func TestZapretManagedScopePreservesOtherConsumers(t *testing.T) {
	for _, tc := range []struct {
		name, base, kind, options string
		strict                    bool
		dnsPort                   uint16
	}{
		{name: "explicit route", base: `{"route":{"final":"direct","rules":[{"outbound":"direct"}]}}`},
		{name: "ordinary VPN", kind: "socks", options: `{"server":"127.0.0.1","server_port":1080}`},
		{name: "VPN detour", kind: "socks", options: `{"detour":"direct"}`, strict: true},
		{name: "selector member", kind: "selector", options: `{"outbounds":["direct"]}`, strict: true},
		{name: "implicit failover Direct", kind: shared.FailoverType, options: `{"outbounds":["vpn"],"failover":{}}`, strict: true},
		{name: "explicit group block", kind: shared.FailoverType, options: `{"outbounds":["vpn"],"failover":{"all_down_policy":"block"}}`},
		{name: "DNS detour", base: `{"dns":{"servers":[{"tag":"remote","type":"tcp","server":"192.0.2.1","detour":"direct"}]}}`, strict: true, dnsPort: 53},
		{name: "HTTP client detour", base: `{"http_clients":[{"tag":"download","detour":"direct"}]}`, strict: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newFailoverDB(t)
			if err := db.AutoMigrate(&model.Setting{}, &model.Service{}, &model.Endpoint{}); err != nil {
				t.Fatal(err)
			}
			if tc.base != "" {
				if err := db.Create(&model.Setting{Key: "config", Value: tc.base}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Create(&model.Outbound{Tag: "direct", Type: "direct"}).Error; err != nil {
				t.Fatal(err)
			}
			if tc.kind != "" {
				if err := db.Create(&model.Outbound{Tag: "candidate", Type: tc.kind, Options: json.RawMessage(tc.options)}).Error; err != nil {
					t.Fatal(err)
				}
			}
			input, err := ZapretValidation(db, []zapretactivation.Request{{OutboundRef: "direct", StrategyRef: "local"}})
			if err != nil || input.AllowsManagedLocalDirect() == tc.strict {
				t.Fatalf("wrong admission for consumer: %+v, %v", input, err)
			}
			dns := input.DNS["direct"]
			if tc.dnsPort == 0 && len(dns) != 0 {
				t.Fatalf("unbound DNS claimed a broker requirement: %+v", dns)
			}
			if tc.dnsPort != 0 && (len(dns) != 1 || dns[0] != (zapretactivation.DNSPathRequirement{Port: tc.dnsPort, Family: zapretactivation.DNSFamilyIPv4})) {
				t.Fatalf("unexpected broker DNS requirements: %+v", dns)
			}
		})
	}
}
