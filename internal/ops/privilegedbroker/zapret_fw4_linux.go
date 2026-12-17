//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"errors"
	"fmt"
	"os"

	"github.com/google/nftables"
)

const (
	zapretFW4Executable    = "/sbin/fw4"
	retiredZapretFW4Config = "/etc/solovey-ui/fw4-coexistence"
	retiredZapretFW4Chain  = "solovey_zapret_fw4_v1"
)

// Presence selects a candidate, not an admission. The live hooks and marks
// must still pass. A legacy opt-in can only reject a candidate.
func procdZapretFW4(binary, legacy error) (bool, error) {
	if legacy == nil {
		return false, fmt.Errorf("%w: legacy firewall4 coexistence is retired; migrate to the stock firewall before enabling Zapret", errZapretForeignHooks)
	}
	if !errors.Is(legacy, os.ErrNotExist) || binary != nil && !errors.Is(binary, os.ErrNotExist) {
		return false, fmt.Errorf("%w: unable to determine the installed firewall4 profile", errZapretForeignHooks)
	}
	return binary == nil, nil
}

type zapretFW4Hook struct {
	hook     *nftables.ChainHook
	priority int32
	typeName nftables.ChainType
}

var zapretFW4Hooks = map[string]zapretFW4Hook{
	"input":              {nftables.ChainHookInput, 0, nftables.ChainTypeFilter},
	"forward":            {nftables.ChainHookForward, 0, nftables.ChainTypeFilter},
	"output":             {nftables.ChainHookOutput, 0, nftables.ChainTypeFilter},
	"prerouting":         {nftables.ChainHookPrerouting, 0, nftables.ChainTypeFilter},
	"dstnat":             {nftables.ChainHookPrerouting, -100, nftables.ChainTypeNAT},
	"srcnat":             {nftables.ChainHookPostrouting, 100, nftables.ChainTypeNAT},
	"raw_prerouting":     {nftables.ChainHookPrerouting, -300, nftables.ChainTypeFilter},
	"raw_output":         {nftables.ChainHookOutput, -300, nftables.ChainTypeFilter},
	"mangle_prerouting":  {nftables.ChainHookPrerouting, -150, nftables.ChainTypeFilter},
	"mangle_postrouting": {nftables.ChainHookPostrouting, -150, nftables.ChainTypeFilter},
	"mangle_input":       {nftables.ChainHookInput, -150, nftables.ChainTypeFilter},
	"mangle_output":      {nftables.ChainHookOutput, -150, nftables.ChainTypeRoute},
	"mangle_forward":     {nftables.ChainHookForward, -150, nftables.ChainTypeFilter},
}

func zapretFW4Chain(chain *nftables.Chain) bool {
	return chain.Table.Family == nftables.TableFamilyINet && chain.Table.Name == "fw4"
}

func approvedZapretFW4Hooks(chains []*nftables.Chain) bool {
	var input, output bool
	for _, chain := range chains {
		if !zapretFW4Chain(chain) {
			continue
		}
		if chain.Name == retiredZapretFW4Chain {
			return false
		}
		if chain.Hooknum == nil {
			continue
		}
		hook, known := zapretFW4Hooks[chain.Name]
		if !known || chain.Priority == nil || int32(*chain.Priority) != hook.priority || *chain.Hooknum != *hook.hook || chain.Type != hook.typeName {
			return false
		}
		input = input || chain.Name == "input"
		output = output || chain.Name == "output"
	}
	return input && output
}
