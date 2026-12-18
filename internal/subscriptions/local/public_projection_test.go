package local

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestPublicProjectionRetainsDuplicateCredentialsAndDefaults(t *testing.T) {
	set := &OutboundSet{}
	set.AppendMany([]map[string]any{{"type": "trojan", "tag": "proxy", "password": "a"}, {"type": "trojan", "tag": "proxy", "password": "b"}, {"type": "selector", "tag": "group", "outbounds": []string{"proxy"}, "default": "proxy"}}, []string{"proxy", "proxy", "group"})
	PrependDefaultJSONOutbounds(set)
	if len(set.Outbounds) != 6 || !reflect.DeepEqual(set.Tags, []string{"proxy-3", "proxy-2", "group"}) {
		t.Fatalf("duplicate/default names=%v count=%d", set.Tags, len(set.Outbounds))
	}
	if set.Outbounds[3]["password"] != "a" || set.Outbounds[4]["password"] != "b" {
		t.Fatal("colliding credential was discarded")
	}
	if !reflect.DeepEqual(set.Outbounds[5]["outbounds"], []string{"proxy-3"}) || set.Outbounds[5]["default"] != "proxy-3" {
		t.Fatal("default collision broke references")
	}
}

func TestLinkResolverSkipsVisibleUnsupportedDeliveryDiagnostics(t *testing.T) {
	links := json.RawMessage(`[{"type":"local","uri":"","diagnostic":"unsupported format"},{"type":"local","uri":"trojan://fixture@example.com:443#node"}]`)
	if resolved := ResolveClientLinksWithFetcher(links, LinkModeAll, "", nil); len(resolved) != 1 {
		t.Fatal("empty diagnostic was emitted as a subscription URI")
	}
}
