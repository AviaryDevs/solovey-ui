package local

import (
	"reflect"
	"testing"
)

func TestPrependDefaultJSONOutbounds(t *testing.T) {
	set := &OutboundSet{
		Outbounds: []map[string]interface{}{{"type": "vless", "tag": "node-a"}},
		Tags:      []string{"node-a"},
	}
	PrependDefaultJSONOutbounds(set)
	if len(set.Outbounds) != 4 {
		t.Fatalf("outbound count = %d", len(set.Outbounds))
	}
	selector := set.Outbounds[0]
	if selector["type"] != "selector" || selector["tag"] != "proxy" {
		t.Fatalf("first outbound = %#v", selector)
	}
	refs, ok := selector["outbounds"].([]string)
	if !ok || !reflect.DeepEqual(refs, []string{"auto", "direct", "node-a"}) {
		t.Fatalf("selector refs = %#v", selector["outbounds"])
	}
}
