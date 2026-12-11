//go:build linux && !minimal

package privilegedbroker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/AviaryDevs/solovey-component-zapret/binding/nftables"
	"github.com/AviaryDevs/solovey-host/network/intent"
	"github.com/AviaryDevs/solovey-platform/network/routeevidence"
	"github.com/AviaryDevs/solovey-ui/componenthost/deploymentidentity"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

var errZapretManagedScope = errors.New("stock firewall4 currently supports managed Zapret recovery only for selected local Direct without other Outbound consumers, Zapret TUN, DNS detours or reply hooks")

// ManagedZapretColdStart selects only the closed projection. It grants no
// permission and does not probe or modify the live network. A retired firewall
// configuration can still start ordinary traffic without opening a bound path.
func ManagedZapretColdStart() bool {
	if _, err := os.Lstat(zapretFW4Executable); err != nil {
		return false
	}
	_, err := deploymentidentity.LoadBoundProcdInstalled()
	return err == nil
}

func (l installedZapretLayout) packetPolicy(input zapretactivation.Validation, tun *routeevidence.ZapretTUNScope, replies bool) (intent.ZapretFailurePolicy, error) {
	if !l.procd() {
		return "", nil // systemd retains strict denial and its usual hook checks.
	}
	_, binary := os.Lstat(zapretFW4Executable)
	_, legacy := os.Lstat(retiredZapretFW4Config)
	stock, err := procdZapretFW4(binary, legacy)
	if err != nil || !stock {
		return "", err
	}
	if !input.AllowsManagedLocalDirect() {
		return "", errZapretManagedScope
	}
	for _, binding := range input.Bindings {
		scope := intent.ZapretManagedScope{
			LocalDirect: binding.Outer.IsZero(), TUN: input.TUN != nil || tun != nil,
			DNS: len(input.DNS[binding.OutboundRef]) != 0, NeedsReturn: replies,
		}
		if !scope.AllowsManagedFailure() {
			return "", errZapretManagedScope
		}
	}
	return intent.ZapretManagedLocalDirect, nil
}

// One owner-bound deny protects outstanding marks while the broker still runs.
// On broker loss the kernel retires both owner ports. A fresh broker must prove
// drain before it can grant any replacement mark.
func (z *installedZapret) openManagedDeny(ctx context.Context, namespace uint64, peer PeerIdentity) (*nftables.ZapretOwnedTable, error) {
	if z.managedDeny != nil {
		return nil, Failure(CodeRecoveryRequired, "the previous managed Zapret generation still owns its guard")
	}
	hasRetained, err := z.hasRetainedDeny(ctx, peer)
	if err != nil {
		return nil, err
	}
	if hasRetained {
		return nil, Failure(CodeRecoveryRequired, "retire the previous retained Zapret generation before using the stock firewall")
	}
	guard, err := nftables.CreateZapretDenyTable(ctx, namespace, z.server.BootID)
	if err != nil {
		return nil, err
	}
	if err := proveZapretDrain(ctx, peer, true); err != nil {
		return nil, errors.Join(fmt.Errorf("the previous managed Zapret sockets are not drained: %w", err), guard.Close())
	}
	return guard, nil
}

func (z *installedZapret) retireManagedDeny(ctx context.Context, peer PeerIdentity) error {
	// Admission listeners must have returned before this point.
	if err := proveZapretDrain(ctx, peer, true); err != nil {
		return fmt.Errorf("managed Zapret sockets still need to drain: %w", err)
	}
	return z.closeManagedDeny()
}

func (z *installedZapret) closeManagedDeny() error {
	if z.managedDeny != nil {
		if err := z.managedDeny.Close(); err != nil {
			return err
		}
		z.managedDeny = nil
	}
	if _, err := os.Lstat(zapretSocketRoot); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	gid, err := lookupBrokerGroup()
	if err != nil {
		return err
	}
	if err := reapManagedZapretEndpoints(zapretSocketRoot, gid); err != nil {
		return err
	}
	_ = os.Remove(zapretSocketRoot)
	return nil
}

// The lifetime owner also attempts cleanup when its authenticated Panel
// exits. The pidfd, rather than a process name or a recycled PID, proves
// exit. Outstanding TCP buffers must still be accounted for by the kernel.
func (z *installedZapret) finishManagedPath(path *installedZapretPath, peer PeerIdentity) {
	z.server.mutation.Lock()
	defer z.server.mutation.Unlock()
	if z.active != path || path.stopErr != nil {
		return
	}
	ctx, cancel := context.WithTimeout(z.ctx, 2*time.Second)
	defer cancel()
	if err := peerAlive(peer); peerAttestationClass(err) == PeerAttestationConnectorDeath {
		if err := inspectZapretTCPDrain(ctx, peer.UID, true); err != nil {
			fmt.Fprintln(os.Stderr, "installed Zapret after Panel exit:", err)
			return
		}
	} else if err := proveZapretDrain(ctx, peer, true); err != nil {
		return // The running Panel must first retire its affected connections.
	}
	if err := z.closeManagedDeny(); err != nil {
		fmt.Fprintln(os.Stderr, "installed Zapret managed cleanup:", err)
		return
	}
	z.active = nil
}

// Only the managed local path uses this active observation. The existing
// lifetime and grant fence call it without creating or replacing any rules.
func verifyManagedZapretNetwork(ctx context.Context, egress routeevidence.ZapretEgress, verifyTable func(context.Context) error, generation *uint32) error {
	if err := checkZapretPacketHooks(ctx, nil, false, true, true, verifyTable); err != nil {
		return err
	}
	verified, err := nftables.VerifyZapretFW4Marks(ctx, *generation)
	if err != nil {
		return fmt.Errorf("%w: cannot verify live firewall mark handling: %v", errZapretForeignHooks, err)
	}
	*generation = verified
	if err := routeevidence.CheckManagedZapretEgressAdmission(ctx, int(egress.IfIndex)); err != nil {
		return err
	}
	current, err := routeevidence.ObserveZapretLinuxEgress(ctx, egress.IfIndex, true, egress.IPv6Gateway.IsValid())
	if err != nil {
		return err
	}
	if current != egress {
		return errors.New("the approved Zapret egress route changed")
	}
	return nil
}

// Keep the Core's protect_path stable during a retry of the exact same
// binding. A new resource generation still receives a new mark and nonce.
func managedZapretEndpoints(batch zapretactivation.BatchRequest, selected InstalledZapretStrategies, enabled bool) ([]string, error) {
	expected := batch.Recovery
	if !enabled {
		if batch.RequireManaged || len(expected) != 0 {
			return nil, errZapretManagedScope
		}
		return nil, nil
	}
	if len(selected.Intents) != len(batch.Bindings) || expected != nil && len(expected) != len(batch.Bindings) {
		return nil, errZapretSocket
	}
	endpoints := make([]string, len(batch.Bindings))
	for i := range endpoints {
		endpoints[i] = batch.ManagedEndpoint(i)
		if endpoints[i] == "" || expected != nil && (expected[i].Endpoint != endpoints[i] || expected[i].StrategyRevision != selected.Intents[i].StrategyRevision) {
			return nil, errors.New("the managed Zapret binding changed before recovery")
		}
	}
	return endpoints, nil
}

func (p *installedZapretPath) stopAdmission() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.release()
}

// admitSocket and observeReadiness share the same readiness check and lease
// lock. A detected loss cannot race a new marked socket into the old batch.
// The caller owns p.mu through the acknowledgement to the Core dialer.
func (p *installedZapretPath) admitSocket(ctx context.Context, verifyPeer, admit func() error) error {
	if p.ctx.Err() != nil || p.pending {
		return errZapretSocket
	}
	if err := verifyPeer(); err != nil {
		p.release()
		return err
	}
	if err := p.checkReadiness(ctx); err != nil {
		if p.grant.Policy != intent.ZapretManagedLocalDirect {
			p.release()
		}
		fmt.Fprintln(os.Stderr, "installed Zapret batch lost its socket admission fence:", err)
		return err
	}
	return admit()
}

func (p *installedZapretPath) observeReadiness(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.checkReadiness(ctx)
}

func (p *installedZapretPath) checkReadiness(ctx context.Context) error {
	if err := p.ctx.Err(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err := p.verify(ctx)
	if err == nil && p.verifyNetwork != nil {
		err = p.verifyNetwork(ctx)
	}
	if err != nil && p.grant.Policy == intent.ZapretManagedLocalDirect {
		p.release()
	}
	return err
}

func (z *installedZapret) confirmManaged(ctx context.Context, call Request, peer PeerIdentity) (any, error) {
	var expected zapretactivation.ManagedCommit
	if !z.layout.procd() || !zapretPanelPeer(peer, true) || DecodePayload(call.Payload, &expected) != nil ||
		!digestPattern.MatchString(expected.BatchID) || !digestPattern.MatchString(expected.Generation) {
		return nil, Failure(CodeValidation, "invalid managed Zapret confirmation")
	}
	path := z.active
	if path == nil || path.peer != peer.Revision || path.uid != peer.UID ||
		path.grant.Policy != intent.ZapretManagedLocalDirect || path.grant.BatchID != expected.BatchID ||
		len(path.grant.Bindings) == 0 || path.grant.Bindings[0].Generation != expected.Generation {
		return nil, Failure(CodeFence, "managed Zapret confirmation generation changed")
	}
	path.mu.Lock()
	defer path.mu.Unlock()
	if err := path.checkReadiness(ctx); err != nil {
		return nil, Failure(CodeFence, "managed Zapret replacement is no longer ready")
	}
	path.pending = false
	return nil, nil
}
