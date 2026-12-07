//go:build linux && !minimal

package privilegedbroker

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-ui/network/planner"
	"github.com/google/nftables"
)

func TestInstalledZapretFW4Presence(t *testing.T) {
	for _, tc := range []struct {
		name           string
		binary, config error
		tun            bool
		wantLock       bool
		wantReason     string
	}{
		{name: "no firewall4 or opt-in", binary: os.ErrNotExist, config: os.ErrNotExist},
		{name: "stock firewall4", config: os.ErrNotExist, wantReason: "no qualified firewall4 lifecycle"},
		{name: "stale opt-in", binary: os.ErrNotExist, wantReason: "no qualified firewall4 lifecycle"},
		{name: "unreadable firewall4", binary: os.ErrPermission, config: os.ErrNotExist, wantReason: "no qualified firewall4 lifecycle"},
		{name: "historical opt-in still requires attestation", wantLock: true},
		{name: "firewall4 with TUN", tun: true, wantReason: "not TUN or forwarding"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lock, err := checkZapretFW4Presence(tc.binary, tc.config, tc.tun)
			if lock != tc.wantLock {
				t.Errorf("require lock = %t, want %t", lock, tc.wantLock)
			}
			if tc.wantReason == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, errZapretForeignHooks) || !strings.Contains(err.Error(), tc.wantReason) {
				t.Fatalf("got %v, want foreign hook refusal containing %q", err, tc.wantReason)
			}
		})
	}
}

func TestInstalledZapretFW4Inventory(t *testing.T) {
	table := &nftables.Table{Family: nftables.TableFamilyINet, Name: "fw4"}
	marker := &nftables.Chain{Table: table, Name: zapretFW4Mark}
	input := &nftables.Chain{Table: table, Name: "input", Type: nftables.ChainTypeFilter,
		Hooknum: nftables.ChainHookInput, Priority: nftables.ChainPriorityRef(0)}
	output := &nftables.Chain{Table: table, Name: "output", Type: nftables.ChainTypeFilter,
		Hooknum: nftables.ChainHookOutput, Priority: nftables.ChainPriorityRef(0)}
	mangle := &nftables.Chain{Table: table, Name: "mangle_output", Type: nftables.ChainTypeRoute,
		Hooknum: nftables.ChainHookOutput, Priority: nftables.ChainPriorityRef(-150)}
	unknown := &nftables.Chain{Table: table, Name: "earlier_mark", Type: nftables.ChainTypeFilter,
		Hooknum: nftables.ChainHookOutput, Priority: nftables.ChainPriorityRef(-301)}
	wrong := *output
	wrong.Priority = nftables.ChainPriorityRef(10)
	sameName := *output
	sameName.Table = &nftables.Table{Family: nftables.TableFamilyIPv4, Name: "fw4"}
	approved := []*nftables.Chain{marker, input, output, mangle}
	if err := checkZapretHookInventory(t.Context(), approved, nil, true, false, true, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		chains []*nftables.Chain
		fw4    bool
		tun    *planner.ZapretTUNScope
	}{
		{"stock firewall4 hooks", approved[1:], false, nil},
		{"no overlay attestation", approved, false, nil},
		{"no applied marker", approved[1:], true, nil},
		{"wrong priority", []*nftables.Chain{marker, input, &wrong}, true, nil},
		{"extra fw4 base hook", append(append([]*nftables.Chain(nil), approved...), unknown), true, nil},
		{"independent output hook", append(append([]*nftables.Chain(nil), approved...), &sameName), true, nil},
		{"TUN refused", approved, true, &planner.ZapretTUNScope{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkZapretHookInventory(t.Context(), tc.chains, tc.tun, false, false, tc.fw4, nil); !errors.Is(err, errZapretForeignHooks) {
				t.Fatalf("got %v, want foreign hook refusal", err)
			}
		})
	}
}
