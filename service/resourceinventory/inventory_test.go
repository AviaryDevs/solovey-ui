package resourceinventory

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	hostresources "github.com/AviaryDevs/solovey-ui/componenthost/resources"
	"github.com/AviaryDevs/solovey-ui/service/coreinboundcontrol"
)

type fakeSettings struct {
	listen, domain, path, cert, key string
	port                            int
	subListen, subDomain, subPath   string
	subCert, subKey                 string
	subPort                         int
}

func (s fakeSettings) GetListen() (string, error)      { return s.listen, nil }
func (s fakeSettings) GetPort() (int, error)           { return s.port, nil }
func (s fakeSettings) GetWebDomain() (string, error)   { return s.domain, nil }
func (s fakeSettings) GetWebPath() (string, error)     { return s.path, nil }
func (s fakeSettings) GetCertFile() (string, error)    { return s.cert, nil }
func (s fakeSettings) GetKeyFile() (string, error)     { return s.key, nil }
func (s fakeSettings) GetSubListen() (string, error)   { return s.subListen, nil }
func (s fakeSettings) GetSubPort() (int, error)        { return s.subPort, nil }
func (s fakeSettings) GetSubDomain() (string, error)   { return s.subDomain, nil }
func (s fakeSettings) GetSubPath() (string, error)     { return s.subPath, nil }
func (s fakeSettings) GetSubCertFile() (string, error) { return s.subCert, nil }
func (s fakeSettings) GetSubKeyFile() (string, error)  { return s.subKey, nil }

func TestPanelContributorClassifiesWithoutExposingAdminPath(t *testing.T) {
	settings := fakeSettings{listen: "127.0.0.1", port: 2095, domain: "panel.example", path: "/private-admin-token/", cert: "cert.pem", key: "key.pem"}
	items, err := (panelContributor{settings: settings}).ListProtectableResources(t.Context())
	if err != nil || len(items) != 1 {
		t.Fatalf("ListProtectableResources: items=%#v err=%v", items, err)
	}
	item := items[0]
	if item.ID != "core:panel:web" || item.Public || !item.TLS || item.Capabilities.CanServeFallback != hostresources.CapabilityYes {
		t.Fatalf("panel resource = %#v", item)
	}
	payload, _ := json.Marshal(item)
	if strings.Contains(string(payload), "private-admin-token") {
		t.Fatalf("admin path leaked into inventory: %s", payload)
	}
}

func TestSubscriptionContributorUsesStableSafeIdentity(t *testing.T) {
	settings := fakeSettings{subListen: "0.0.0.0", subPort: 8443, subDomain: "sub.example", subPath: "/subscription/secret-path", subCert: "cert.pem", subKey: "key.pem"}
	first, err := (subscriptionContributor{settings: settings}).ListProtectableResources(t.Context())
	if err != nil || len(first) != 1 {
		t.Fatalf("ListProtectableResources: items=%#v err=%v", first, err)
	}
	item := first[0]
	if item.ID != "core:subscription:default" || item.Listen != "0.0.0.0" || item.Port != 8443 || item.Protocol != "http" || !item.Public || !item.TLS {
		t.Fatalf("subscription resource = %#v", item)
	}
	if item.Capabilities.CanServeFallback != hostresources.CapabilityNo || item.Capabilities.SupportsGracefulDrain != hostresources.CapabilityUnknown {
		t.Fatalf("subscription capabilities changed unknown into a boolean: %#v", item.Capabilities)
	}
	payload, _ := json.Marshal(item)
	if strings.Contains(string(payload), "secret-path") {
		t.Fatalf("subscription path leaked into inventory: %s", payload)
	}

	settings.subPath = "/subscription/another-secret"
	settings.subDomain = "SUB.EXAMPLE."
	second, err := (subscriptionContributor{settings: settings}).ListProtectableResources(t.Context())
	if err != nil || len(second) != 1 {
		t.Fatalf("updated subscription inventory: items=%#v err=%v", second, err)
	}
	if second[0].ID != item.ID {
		t.Fatalf("safe display/config change altered subscription identity: %q -> %q", item.ID, second[0].ID)
	}
}

func inventorySnapshot(id uint, inboundType, network string, disposition coreinboundcontrol.CapabilityDisposition) coreinboundcontrol.InboundFallbackSnapshotV1 {
	return coreinboundcontrol.InboundFallbackSnapshotV1{
		Schema:            coreinboundcontrol.InboundSnapshotSchemaV1,
		InboundDatabaseID: id,
		ResourceID:        "core:inbound:" + strconv.FormatUint(uint64(id), 10),
		Tag:               inboundType + "-tag",
		Type:              inboundType,
		Listener: coreinboundcontrol.ListenerShapeV1{
			Network: network, AddressFamily: "ipv4", Bind: "0.0.0.0", Port: 443,
		},
		InboundOptionsDigest:  strings.Repeat("a", 64),
		ConfigurationRevision: strings.Repeat("c", 64),
		Capability: coreinboundcontrol.NativeFallbackCapabilityV1{
			Disposition: disposition, CapabilityResolverRevision: coreinboundcontrol.CapabilityResolverRevisionV1,
		},
	}
}
