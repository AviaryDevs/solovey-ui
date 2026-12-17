//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-platform/network/routeevidence"
	"github.com/google/nftables"
)

func TestInstalledZapretFW4Presence(t *testing.T) {
	for _, tc := range []struct {
		name           string
		binary, config error
		wantStock      bool
		wantReason     string
	}{
		{name: "no firewall4 or opt-in", binary: os.ErrNotExist, config: os.ErrNotExist},
		{name: "stock firewall4 candidate", config: os.ErrNotExist, wantStock: true},
		{name: "stale opt-in", binary: os.ErrNotExist, wantReason: "coexistence is retired"},
		{name: "legacy opt-in with firewall4", wantReason: "coexistence is retired"},
		{name: "unreadable retired config", config: os.ErrPermission, wantReason: "unable to determine"},
		{name: "unreadable firewall4", binary: os.ErrPermission, config: os.ErrNotExist, wantReason: "unable to determine"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stock, err := procdZapretFW4(tc.binary, tc.config)
			if stock != tc.wantStock {
				t.Errorf("stock candidate = %t, want %t", stock, tc.wantStock)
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
	marker := &nftables.Chain{Table: table, Name: retiredZapretFW4Chain}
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
	approved := []*nftables.Chain{input, output, mangle}
	if err := checkZapretHookInventory(t.Context(), approved, nil, false, false, true, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		chains  []*nftables.Chain
		stock   bool
		tun     *routeevidence.ZapretTUNScope
		replies bool
	}{
		{"strict never receives the stock exception", approved, false, nil, false},
		{"legacy marker does not qualify as stock", append([]*nftables.Chain{marker}, approved...), true, nil, false},
		{"firewall not running", nil, true, nil, false},
		{"missing input", approved[1:], true, nil, false},
		{"wrong priority", []*nftables.Chain{input, &wrong}, true, nil, false},
		{"extra fw4 base hook", append(append([]*nftables.Chain(nil), approved...), unknown), true, nil, false},
		{"independent output hook", append(append([]*nftables.Chain(nil), approved...), &sameName), true, nil, false},
		{"TUN refused", approved, true, &routeevidence.ZapretTUNScope{}, false},
		{"reply hooks refused", approved, true, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkZapretHookInventory(t.Context(), tc.chains, tc.tun, tc.replies, false, tc.stock, nil); !errors.Is(err, errZapretForeignHooks) {
				t.Fatalf("got %v, want foreign hook refusal", err)
			}
		})
	}
}
