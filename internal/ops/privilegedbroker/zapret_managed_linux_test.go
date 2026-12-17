//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-component-zapret/binding/nftables"
	"github.com/AviaryDevs/solovey-host/network/intent"
	"github.com/AviaryDevs/solovey-platform/network/routeevidence"
	"github.com/AviaryDevs/solovey-runtime/network/planner"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"golang.org/x/sys/unix"
)

func TestManagedZapretReadinessFailureRevokesGeneration(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	lostQueue := errors.New("queue disappeared")
	p := &installedZapretPath{ctx: ctx, release: cancel, verify: func(context.Context) error { return lostQueue },
		grant: zapretactivation.BatchGrant{Policy: intent.ZapretManagedLocalDirect}}
	if err := p.observeReadiness(t.Context()); !errors.Is(err, lostQueue) || ctx.Err() == nil {
		t.Fatalf("err=%v, lifetime=%v", err, ctx.Err())
	}
	p.verify = func(context.Context) error { t.Fatal("observation checked a retired path"); return nil }
	if err := p.observeReadiness(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestManagedZapretAdmissionChecksLiveNetworkAndConfirmation(t *testing.T) {
	lifetime, cancel := context.WithCancel(t.Context())
	defer cancel()
	changed := errors.New("firewall policy changed")
	checked := false
	p := &installedZapretPath{ctx: lifetime, release: cancel, pending: true,
		grant:         zapretactivation.BatchGrant{Policy: intent.ZapretManagedLocalDirect},
		verify:        func(context.Context) error { return nil },
		verifyNetwork: func(context.Context) error { checked = true; return changed }}
	peer := func() error { return nil }
	admit := func() error { t.Fatal("marked a socket without a verified generation"); return nil }
	if err := p.admitSocket(t.Context(), peer, admit); !errors.Is(err, errZapretSocket) || checked || lifetime.Err() != nil {
		t.Fatalf("pending generation: err=%v, checked=%t, context=%v", err, checked, lifetime.Err())
	}
	p.pending = false
	if err := p.admitSocket(t.Context(), peer, admit); !errors.Is(err, changed) || !checked || lifetime.Err() == nil {
		t.Fatalf("failed generation: err=%v, checked=%t, context=%v", err, checked, lifetime.Err())
	}
	if err := p.admitSocket(t.Context(), peer, admit); !errors.Is(err, errZapretSocket) {
		t.Fatalf("retired generation: %v", err)
	}
}

func TestManagedZapretBindingProofBeforeRecovery(t *testing.T) {
	batch := zapretactivation.BatchRequest{BatchID: strings.Repeat("b", 64), Validation: zapretactivation.Validation{Bindings: []zapretactivation.Request{{OutboundRef: "direct"}}}}
	selected := InstalledZapretStrategies{Intents: []intent.ZapretPacketPathIntent{{StrategyRevision: strings.Repeat("c", 64)}}}
	endpoints, err := managedZapretEndpoints(batch, selected, true)
	if err != nil || len(endpoints) != 1 {
		t.Fatalf("endpoints=%v, err=%v", endpoints, err)
	}
	batch.Recovery = []zapretactivation.ManagedBindingIdentity{{Endpoint: endpoints[0], StrategyRevision: selected.Intents[0].StrategyRevision}}
	if next, err := managedZapretEndpoints(batch, selected, true); err != nil || next[0] != endpoints[0] {
		t.Fatalf("retry=%v, err=%v", next, err)
	}
	if _, err := managedZapretEndpoints(batch, selected, false); err == nil {
		t.Fatal("accepted managed recovery as strict acquisition")
	}
	selected.Intents[0].StrategyRevision = strings.Repeat("d", 64)
	if _, err := managedZapretEndpoints(batch, selected, true); err == nil {
		t.Fatal("accepted changed strategy")
	}
}

// This opt-in test cannot run its kernel writes in the device's primary
// network namespace. It exercises the production owner and retirement code.
func TestManagedZapretKernel(t *testing.T) {
	if os.Getenv("SOLOVEY_MANAGED_KERNEL_TEST") != "1" {
		t.Skip("requires explicit isolated kernel run")
	}
	if os.Getenv("SOLOVEY_MANAGED_KERNEL_CHILD") == "" {
		if os.Getenv("SOLOVEY_MANAGED_FW4_TEST") == "1" {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			egress, queues, err := observeInstalledZapretNetwork(ctx, os.Getenv("SOLOVEY_MANAGED_FW4_EGRESS"), false, nil, false, false, true, nil)
			cancel()
			if err != nil {
				t.Fatalf("live stock firewall admission: %v", err)
			}
			t.Logf("stock firewall and egress inventory passed: interface=%d queues=%v", egress.IfIndex, queues)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestManagedZapretKernel$", "-test.v")
		cmd.Env = append(os.Environ(), "SOLOVEY_MANAGED_KERNEL_CHILD=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: unix.CLONE_NEWNET}
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("isolated child: %v\n%s", err, output)
		}
		t.Log(string(output))
		return
	}
	self, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	init, err := os.Readlink("/proc/1/ns/net")
	if err != nil || init == self {
		t.Fatal("private network namespace was not established")
	}
	loopback, err := net.InterfaceByName("lo")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	strictErr := routeevidence.CheckZapretEgressAdmission(ctx, loopback.Index)
	if err := routeevidence.CheckManagedZapretEgressAdmission(ctx, loopback.Index); err != nil {
		t.Fatalf("managed egress: %v (strict: %v)", err, strictErr)
	}
	t.Logf("egress managed=PASS, strict=%v", strictErr)
	namespace, err := currentZapretNamespace()
	if err != nil {
		t.Fatal(err)
	}
	deny, err := nftables.CreateZapretDenyTable(ctx, namespace, "isolated-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deny.Close() })
	if err := deny.Verify(ctx); err != nil {
		t.Fatal(err)
	}
	pid := os.Getpid()
	peerFD, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(peerFD)
	peer := PeerIdentity{PID: pid, livenessFD: peerFD, hasLiveness: true, UID: uint32(os.Getuid())}
	for _, protocol := range []struct {
		name         string
		kind, number int
	}{
		{"TCP before connect", unix.SOCK_STREAM, unix.IPPROTO_TCP},
		{"UDP before bind", unix.SOCK_DGRAM, unix.IPPROTO_UDP},
	} {
		t.Run(protocol.name, func(t *testing.T) {
			assertManagedZapretSocketDrain(t, ctx, peer, protocol.kind, protocol.number)
		})
	}
	if err := deny.Close(); err != nil {
		t.Fatal(err)
	}
	absent, err := nftables.PersistentZapretDenyAbsent(ctx, namespace)
	if err != nil || !absent {
		t.Fatalf("retired table still exists: absent=%v err=%v", absent, err)
	}
}

func assertManagedZapretSocketDrain(t *testing.T, ctx context.Context, peer PeerIdentity, kind, number int) {
	t.Helper()
	client, err := unix.Socket(unix.AF_INET, kind|unix.SOCK_CLOEXEC, number)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if client >= 0 {
			_ = unix.Close(client)
		}
	}()
	if err := unix.SetsockoptInt(client, unix.SOL_SOCKET, unix.SO_MARK, int(planner.ZapretSocketMarkBit|1)); err != nil {
		t.Fatal(err)
	}
	err = proveZapretDrain(ctx, peer, true)
	if err == nil || !strings.Contains(err.Error(), "still holds a marked Zapret socket") {
		t.Fatal(fmt.Errorf("expected retained descriptor refusal: %w", err))
	}
	if err := unix.Close(client); err != nil {
		t.Fatal(err)
	}
	client = -1
	if err := proveZapretDrain(ctx, peer, true); err != nil {
		t.Fatal(err)
	}
}
