//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-component-zapret/binding/dnspath"
	packetfilter "github.com/AviaryDevs/solovey-component-zapret/binding/nftables"
	"github.com/AviaryDevs/solovey-platform/brokerstate"
	"github.com/AviaryDevs/solovey-platform/brokertransport"
	"github.com/AviaryDevs/solovey-platform/network/routeevidence"
	"github.com/AviaryDevs/solovey-runtime/network/planner"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"github.com/google/nftables"
)

type testNativeTrace struct{ io.Writer }

func TestInstalledZapretRoutingMarkRequiresHostDelegation(t *testing.T) {
	const mark = uint32(0x40000000)
	profile := installedZapretProfile{RoutingMarks: []uint32{mark, mark | 1}}
	for _, tc := range []struct {
		mark uint32
		want string
	}{
		{0, ""}, {mark, ""}, {0x80000000, "does not delegate"}, {mark | 1, "overlaps Zapret"},
	} {
		binding := zapretactivation.Request{Dial: zapretactivation.DialBinding{RoutingMark: tc.mark}}
		err := profile.verifyDialBindings([]zapretactivation.Request{binding}, 0)
		if tc.want == "" && err != nil || tc.want != "" && (!errors.Is(err, errZapretDialBinding) || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("routing mark %#x returned %v, want %q", tc.mark, err, tc.want)
		}
	}
}

func TestInstalledZapretReplyHookOrdering(t *testing.T) {
	input := func(table, name string, priority int32) *nftables.Chain {
		return &nftables.Chain{Table: &nftables.Table{Name: table, Family: nftables.TableFamilyINet},
			Name: name, Hooknum: nftables.ChainHookInput, Priority: nftables.ChainPriorityRef(nftables.ChainPriority(priority))}
	}
	check := func(replies, hasDeny bool, verify func(context.Context) error, chains ...*nftables.Chain) error {
		return checkZapretHookInventory(t.Context(), chains, nil, replies, hasDeny, false, verify)
	}
	early := input("ordinary", "filter", 0)
	late := input("foreign", "overlap", packetfilter.ZapretReplyPrecheckPriority)
	terminal := input("foreign", "after_guard", packetfilter.ZapretReplyGuardPriority+1)
	if err := check(true, false, nil, early); err != nil {
		t.Fatalf("ordinary INPUT should remain independent: %v", err)
	}
	if err := check(false, false, nil, early, late, terminal); err != nil {
		t.Fatalf("outgoing-only preflight must not gate foreign INPUT: %v", err)
	}
	for _, chain := range []*nftables.Chain{late, terminal, input(planner.ZapretDenyTable, "deny_unadmitted_reply", packetfilter.ZapretReplyGuardPriority)} {
		if err := check(true, false, nil, early, chain); !errors.Is(err, errZapretReplyHook) {
			t.Fatalf("conflicting or unowned INPUT hook %s accepted: %v", chain.Name, err)
		}
	}
	retained := input(planner.ZapretDenyTable, "deny_unadmitted_reply", packetfilter.ZapretReplyGuardPriority)
	live := input(planner.ZapretInstalledTable, "verify_reply", packetfilter.ZapretReplyGuardPriority-1)
	if err := check(true, true, nil, early, retained); err != nil {
		t.Fatalf("matching hook with retained evidence rejected: %v", err)
	}
	if err := check(true, true, nil, early, retained, live); !errors.Is(err, errZapretReplyHook) {
		t.Fatalf("unverified live table accepted: %v", err)
	}
	verifyErr := errors.New("live owner changed")
	if err := check(true, true, func(context.Context) error { return verifyErr }, early, retained, live); !errors.Is(err, verifyErr) {
		t.Fatalf("live table verification was skipped: %v", err)
	}
}

func TestInstalledZapretKernelTUNReservesOnlyApprovalHooks(t *testing.T) {
	scope := &routeevidence.ZapretTUNScope{LocalTCP: netip.MustParseAddr("192.0.2.1")}
	input := func(table, name string, priority int32) *nftables.Chain {
		return &nftables.Chain{Table: &nftables.Table{Name: table, Family: nftables.TableFamilyINet},
			Name: name, Hooknum: nftables.ChainHookInput, Priority: nftables.ChainPriorityRef(nftables.ChainPriority(priority))}
	}
	check := func(hasDeny bool, verify func(context.Context) error, chains ...*nftables.Chain) error {
		return checkZapretHookInventory(t.Context(), chains, scope, false, hasDeny, false, verify)
	}
	if err := check(false, nil, input("foreign", "early", -152), input("foreign", "late", -148)); err != nil {
		t.Fatalf("unrelated INPUT hooks rejected: %v", err)
	}
	for _, priority := range []int32{-151, -150, -149} {
		if err := check(false, nil, input("foreign", "collision", priority)); !errors.Is(err, errZapretTUNProfile) {
			t.Fatalf("conflicting INPUT priority %d accepted: %v", priority, err)
		}
	}
	retained := input(planner.ZapretDenyTable, "deny_tun_input", -149)
	if err := check(false, nil, retained); !errors.Is(err, errZapretTUNProfile) {
		t.Fatalf("unowned deny hook accepted: %v", err)
	}
	live := input(planner.ZapretInstalledTable, "scoped_tun_tcp", -150)
	verify := errors.New("live owner changed")
	if err := check(true, func(context.Context) error { return verify }, retained, live); !errors.Is(err, verify) {
		t.Fatalf("live owner verification skipped: %v", err)
	}
}

func (t testNativeTrace) MatchedProfiles(binding int) []string {
	if binding == 0 {
		return []string{"http-a"}
	}
	return nil
}

func TestInstalledZapretObserveReturnsOnlyVerifiedGeneration(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	peer := PeerIdentity{UID: 1000, Revision: strings.Repeat("1", 64)}
	id := strings.Repeat("2", 64)
	input, err := json.Marshal(zapretactivation.BatchIdentity{BatchID: id})
	if err != nil {
		t.Fatal(err)
	}
	owner := installedZapret{active: &installedZapretPath{
		ctx: ctx, peer: peer.Revision, uid: peer.UID, queue: 401, trace: testNativeTrace{io.Discard},
		grant: zapretactivation.BatchGrant{BatchID: id, Bindings: []zapretactivation.Grant{{
			Request:          zapretactivation.Request{OutboundRef: "a", StrategyRef: "strategy"},
			StrategyRevision: strings.Repeat("3", 64),
		}, {
			Request:          zapretactivation.Request{OutboundRef: "b", StrategyRef: "another"},
			StrategyRevision: strings.Repeat("4", 64),
		}}},
		verify: func(context.Context) error { return nil },
	}}
	value, err := owner.observe(ctx, Request{Payload: input}, peer)
	got, ok := value.([]zapretactivation.AppliedBinding)
	if err != nil || !ok || len(got) != 2 || got[0].Queue != 401 || got[0].OutboundRef != "a" ||
		got[0].NativeMatches == nil || !slices.Equal(got[0].NativeMatches.Profiles, []string{"http-a"}) ||
		got[1].OutboundRef != "b" || got[1].NativeMatches == nil || len(got[1].NativeMatches.Profiles) != 0 {
		t.Fatalf("wrong active queue or profile observations: %+v, %v", value, err)
	}
	owner.active.grant.BatchID = strings.Repeat("5", 64)
	if value, err := owner.observe(ctx, Request{Payload: input}, peer); err == nil || value != nil {
		t.Fatalf("retired generation returned profile observations: %+v, %v", value, err)
	}
	owner.active.grant.BatchID = id
	owner.active.verify = func(context.Context) error { return errZapretSocket }
	if value, err := owner.observe(ctx, Request{Payload: input}, peer); err == nil || value != nil {
		t.Fatalf("observation reported an unverified queue: %+v, %v", value, err)
	}
	owner.active.verify = func(context.Context) error { return context.DeadlineExceeded }
	value, err = owner.observe(ctx, Request{Payload: input}, peer)
	var publicErr *PublicError
	if value != nil || !errors.As(err, &publicErr) || publicErr.Code != CodeDeadline {
		t.Fatalf("observation deadline was not classified separately: %+v, %v", value, err)
	}
}

func TestInstalledZapretUDPHopCoveragePublicRejection(t *testing.T) {
	if !errors.Is(dnspath.ErrUDPHopScope, dnspath.ErrOuterScope) {
		t.Fatal("UDP hop coverage must be classified as an outer transport validation failure")
	}
	code, detail := brokerstate.PublicFailure(Failure(CodeValidation, dnspath.ErrUDPHopScope.Error()))
	response := failureResponse(Request{}, code, detail)
	if response.Code != CodeValidation || !strings.Contains(response.Message, "must cover all configured UDP hops") {
		t.Fatalf("broker returned no usable hop coverage reason: %+v", response)
	}
}

func TestInstalledZapretSecondSocketRollback(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires a disposable root-owned Unix socket directory")
	}
	root, err := os.MkdirTemp("/run", "zapret-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(root) })
	const gid = 65534
	if err := os.Chown(root, 0, gid); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o750); err != nil {
		t.Fatal(err)
	}
	first, second := strings.Repeat("1", 64), strings.Repeat("2", 64)
	blocked := zapretSocketPath(root, second)
	if err := os.WriteFile(blocked, []byte("unowned witness"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(blocked) })
	endpoints, err := bindZapretSocketBatch(t.Context(), root, gid, []ZapretSocketGrant{{Generation: first}, {Generation: second}})
	for _, endpoint := range endpoints {
		_ = endpoint.Close()
	}
	if !errors.Is(err, brokertransport.ErrSocketPathNotVacant) || !strings.HasPrefix(err.Error(), "cannot publish Zapret socket 2:") || len(endpoints) != 0 {
		t.Fatalf("expected failure only after member 1 bound: %v", err)
	}
	if _, err := os.Lstat(zapretSocketPath(root, first)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("member 1 was not rolled back: %v", err)
	}
	if got, err := os.ReadFile(blocked); err != nil || string(got) != "unowned witness" {
		t.Fatalf("rollback touched the foreign path: %q, %v", got, err)
	}
}

func TestInstalledZapretCatalogAuthority(t *testing.T) {
	root := json.RawMessage(`{"id":"operator"}`)
	const ref = zapretactivation.ManagedStrategyPrefix + "tls"
	managed := json.RawMessage(`{"id":"` + ref + `"}`)
	profile := installedZapretProfile{OutboundRefs: []string{"a", "b"}, Strategies: []json.RawMessage{root}}
	input := zapretactivation.Validation{Bindings: []zapretactivation.Request{
		{OutboundRef: "a", StrategyRef: "operator"}, {OutboundRef: "b", StrategyRef: ref},
	}, Definitions: map[string]json.RawMessage{ref: managed}}
	if _, err := profile.selectStrategies(input); err == nil {
		t.Fatal("editor delegation must be explicit")
	}
	profile.AllowManagedStrategies = true
	got, err := profile.selectStrategies(input)
	if err != nil || string(got[0]) != string(root) || string(got[1]) != string(managed) {
		t.Fatalf("authorized mixed catalog: %s %v", got, err)
	}
	input.Definitions["operator"] = managed
	if _, err := profile.selectStrategies(input); err == nil {
		t.Fatal("attempt to replace a root-owned strategy")
	}
	delete(input.Definitions, "operator")
	input.Bindings[1].OutboundRef = "foreign"
	if _, err := profile.selectStrategies(input); err == nil {
		t.Fatal("editor delegated the outbound allowlist")
	}
	input.Bindings[1].OutboundRef = "b"
	delete(input.Definitions, ref)
	if _, err := profile.selectStrategies(input); err == nil {
		t.Fatal("missing editor strategy admitted")
	}
}
