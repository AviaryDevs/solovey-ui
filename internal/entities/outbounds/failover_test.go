package outbounds

import (
	"encoding/json"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newFailoverDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		if strings.Contains(err.Error(), "requires cgo") {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Outbound{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestValidateFailoverGroup(t *testing.T) {
	db := newFailoverDB(t)
	rows := []model.Outbound{
		{Type: "direct", Tag: "direct", Options: json.RawMessage(`{}`)},
		{Type: "socks", Tag: "primary", Options: json.RawMessage(`{}`)},
		{Type: "socks", Tag: "backup", Options: json.RawMessage(`{}`)},
		{Type: "socks", Tag: "final", Options: json.RawMessage(`{}`)},
		{Type: "selector", Tag: "selector", Options: json.RawMessage(`{"outbounds":["primary"]}`)},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	group := func(options string) model.Outbound {
		return model.Outbound{Type: shared.FailoverType, Tag: "group", Options: json.RawMessage(options)}
	}
	if err := validateFailoverGroup(db, group(`{"outbounds":["primary","backup"]}`)); err != nil {
		t.Fatalf("valid group rejected: %v", err)
	}
	if err := validateFailoverGroup(db, group(`{"outbounds":["primary"],"final":"reject"}`)); err != nil {
		t.Fatalf("reject final rejected: %v", err)
	}
	if err := validateFailoverGroup(db, group(`{"outbounds":["primary"],"final":"final"}`)); err != nil {
		t.Fatalf("custom final rejected: %v", err)
	}
	// Build the catalog through SQLite, then apply Panel's SSRF policy.
	if err := validateFailoverGroup(db, group(`{"outbounds":["primary"],"failover":{"probe_target":"http://169.254.169.254/"}}`)); err == nil || err.Error() != "probe target host is not allowed" {
		t.Fatalf("Panel probe authority did not reject infrastructure address: %v", err)
	}
	if err := validateFailoverGroup(db, group(`{"outbounds":["missing"]}`)); err == nil {
		t.Fatal("missing member accepted through the SQL adapter")
	}

}

func TestGetAllConfigAssemblesFailoverAndPicksDirectFallback(t *testing.T) {
	db := newFailoverDB(t)
	rows := []model.Outbound{
		{Type: "direct", Tag: "direct", Options: json.RawMessage(`{}`)},
		{Type: "socks", Tag: "primary", Options: json.RawMessage(`{"server":"127.0.0.1","server_port":1080}`)},
		{Type: shared.FailoverType, Tag: "group", Options: json.RawMessage(`{"outbounds":["primary"]}`)},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	configs, err := GetAllConfig(db)
	if err != nil {
		t.Fatal(err)
	}
	var group map[string]any
	if err := json.Unmarshal(configs[2], &group); err != nil {
		t.Fatal(err)
	}
	if group["type"] != "selector" {
		t.Fatalf("runtime type = %v, want selector", group["type"])
	}
}

func TestGetAllConfigAddsRejectSupportOnce(t *testing.T) {
	db := newFailoverDB(t)
	rows := []model.Outbound{
		{Type: "socks", Tag: "primary", Options: json.RawMessage(`{"server":"127.0.0.1","server_port":1080}`)},
		{Type: shared.FailoverType, Tag: "first", Options: json.RawMessage(`{"outbounds":["primary"],"final":"reject"}`)},
		{Type: shared.FailoverType, Tag: "second", Options: json.RawMessage(`{"outbounds":["primary"],"final":"reject"}`)},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	configs, err := GetAllConfig(db)
	if err != nil {
		t.Fatal(err)
	}
	blockCount := 0
	for _, config := range configs {
		var decoded map[string]any
		if err := json.Unmarshal(config, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded["type"] == "block" && decoded["tag"] == shared.FailoverRejectOutboundTag {
			blockCount++
		}
	}
	if blockCount != 1 {
		t.Fatalf("reject support outbounds = %d, want 1", blockCount)
	}
}

func TestLoadFailoverGroupsResolvesFinalTag(t *testing.T) {
	db := newFailoverDB(t)
	rows := []model.Outbound{
		{Type: "direct", Tag: "direct", Options: json.RawMessage(`{}`)},
		{Type: "socks", Tag: "primary", Options: json.RawMessage(`{"server":"127.0.0.1","server_port":1080}`)},
		{Type: "socks", Tag: "backup-final", Options: json.RawMessage(`{"server":"127.0.0.2","server_port":1080}`)},
		{Type: shared.FailoverType, Tag: "custom", Options: json.RawMessage(`{"outbounds":["primary"],"final":"backup-final"}`)},
		{Type: shared.FailoverType, Tag: "reject", Options: json.RawMessage(`{"outbounds":["primary"],"final":"reject"}`)},
		{Type: shared.FailoverType, Tag: "direct-final", Options: json.RawMessage(`{"outbounds":["primary"]}`)},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	groups, err := LoadFailoverGroups(db)
	if err != nil {
		t.Fatal(err)
	}
	finalByTag := make(map[string]string, len(groups))
	for _, group := range groups {
		finalByTag[group.Tag] = group.FinalTag
	}
	if finalByTag["custom"] != "backup-final" {
		t.Fatalf("custom final = %q, want backup-final", finalByTag["custom"])
	}
	if finalByTag["reject"] != shared.FailoverRejectOutboundTag {
		t.Fatalf("reject final = %q, want %q", finalByTag["reject"], shared.FailoverRejectOutboundTag)
	}
	if finalByTag["direct-final"] != shared.DirectTag {
		t.Fatalf("direct final = %q, want %q", finalByTag["direct-final"], shared.DirectTag)
	}
}

func TestLoadFailoverGroupsRejectsMalformedStoredGroup(t *testing.T) {
	db := newFailoverDB(t)
	row := model.Outbound{Type: shared.FailoverType, Tag: "broken", Options: json.RawMessage(`{"outbounds":[]}`)}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFailoverGroups(db); err == nil {
		t.Fatal("malformed stored failover group was silently omitted")
	}
}

func TestFailoverAllDownPolicyUsesCanonicalRuntimeSupport(t *testing.T) {
	for _, policy := range []string{shared.AllDownPolicyHoldCurrent, shared.AllDownPolicyBlock, shared.AllDownPolicyDirect} {
		t.Run(policy, func(t *testing.T) {
			db := newFailoverDB(t)
			rows := []model.Outbound{
				{Type: "direct", Tag: "direct", Options: json.RawMessage("{}")},
				{Type: "socks", Tag: "primary", Options: json.RawMessage("{}")},
			}
			if err := db.Create(&rows).Error; err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(map[string]any{"outbounds": []string{"primary"}, "final": "historical-inactive", "failover": map[string]any{"all_down_policy": policy}})
			group := model.Outbound{Type: shared.FailoverType, Tag: "group", Options: raw}
			if err := validateFailoverGroup(db, group); err != nil {
				t.Fatal(err)
			}
			configs, err := shared.AssembleOutbounds(group.Tag, group.Options, "direct")
			if err != nil {
				t.Fatal(err)
			}
			var selector struct {
				Outbounds []string
				Failover  any
			}
			if err := json.Unmarshal(configs[len(configs)-1], &selector); err != nil {
				t.Fatal(err)
			}
			wantFinal := ""
			switch policy {
			case shared.AllDownPolicyBlock:
				wantFinal = shared.FailoverRejectOutboundTag
				if len(configs) != 2 || !shared.IsRejectSupport(configs[0]) {
					t.Fatal("block policy omitted canonical reject support")
				}
			case shared.AllDownPolicyDirect:
				wantFinal = "direct"
			}
			if wantFinal == "" && len(selector.Outbounds) != 1 {
				t.Fatalf("hold policy gained hidden fallback: %v", selector.Outbounds)
			}
			if wantFinal != "" && (len(selector.Outbounds) != 2 || selector.Outbounds[1] != wantFinal) {
				t.Fatalf("wrong policy projection: %v", selector.Outbounds)
			}
			if selector.Failover != nil {
				t.Fatal("Panel policy leaked into core options")
			}
			if err := db.Create(&group).Error; err != nil {
				t.Fatal(err)
			}
			groups, err := LoadFailoverGroups(db)
			if err != nil || len(groups) != 1 || groups[0].AllDownPolicy != policy || groups[0].FinalTag != wantFinal {
				t.Fatalf("lost selection policy: %+v, %v", groups, err)
			}
		})
	}
}
