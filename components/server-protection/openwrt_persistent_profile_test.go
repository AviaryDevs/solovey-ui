//go:build !minimal

package serverprotection

import (
	"testing"

	openwrtdeployment "github.com/AviaryDevs/solovey-ui/deploy/openwrt"
)

func TestOpenWrtProtectionUsesPersistentDatabaseProfile(t *testing.T) {
	profile := openwrtdeployment.DefaultProfile()
	if err := profile.Validate(); err != nil || profile.DatabaseFolder != openwrtdeployment.DefaultDatabaseFolder {
		t.Fatalf("locked OpenWrt persistent database profile=%#v err=%v", profile, err)
	}
}
