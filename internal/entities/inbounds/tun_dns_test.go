package entityinbounds

import (
	"encoding/json"
	"testing"
)

func TestTUNDNSSaveUsesOwnerAuthorization(t *testing.T) {
	_, err := DecodeForSave(nil, json.RawMessage(`{"type":"tun","tag":"tun-test","dns_mode":"native"}`))
	if err == nil {
		t.Fatal("save bypassed interface-DNS authorization")
	}
	_, err = DecodeForSave(nil, json.RawMessage(`{"type":"tun","tag":"tun-test","dns_mode":"disabled"}`))
	if err != nil {
		t.Fatal(err)
	}
}
