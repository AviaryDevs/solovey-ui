//go:build linux && !minimal

package blockcheck

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	feature "github.com/AviaryDevs/solovey-component-blockcheck"
	"github.com/AviaryDevs/solovey-host/hostref"
	"github.com/AviaryDevs/solovey-platform/network/ordinarypath"
	broker "github.com/AviaryDevs/solovey-ui/internal/ops/privilegedbroker"
)

func hostBaselineAvailable(ctx context.Context) bool {
	_, err := newHostBaseline(ctx)
	return err == nil
}

func openHostBaseline(ctx context.Context, host hostref.Ref, selection feature.PathSelection) (feature.Path, error) {
	if selection.Ref != "" || selection.Resolver != "" {
		return feature.Path{}, feature.ErrInvalidRun
	}
	baseline, err := newHostBaseline(ctx)
	if err != nil {
		return feature.Path{}, err
	}
	return feature.Path{
		Evidence: feature.PathEvidence{Host: host, Mode: feature.HostBaseline, Scope: "ordinary-host-socket", Context: "host-system-dns"},
		Current:  baseline.current,
		Resolve:  baseline.resolve,
		DialTCP:  baseline.dialTarget("tcp"),
		DialUDP:  baseline.dialTarget("udp"),
		EchoICMP: baseline.echoICMP,
	}, nil
}

type hostBaseline struct {
	client    *broker.Client
	namespace uint64
	path      ordinarypath.Path
}

func newHostBaseline(ctx context.Context) (hostBaseline, error) {
	client := broker.NewClient(broker.RolePanel)
	observed, err := observeBaseline(ctx, client)
	if err != nil {
		return hostBaseline{}, err
	}
	path, err := ordinarypath.Open(ctx, observed.Namespace)
	return hostBaseline{client: client, namespace: observed.Namespace, path: path}, blockCheckPathError(err)
}

func (b hostBaseline) current(ctx context.Context) error {
	observed, err := observeBaseline(ctx, b.client)
	if err != nil {
		return err
	}
	if observed.Namespace != b.namespace {
		return feature.ErrBaselineUnobservable
	}
	return nil
}

func observeBaseline(ctx context.Context, client *broker.Client) (broker.HostBaselineObservation, error) {
	var result broker.HostBaselineObservation
	budget := feature.ProbeBudget
	if deadline, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(deadline))
		if budget <= 0 {
			return result, context.DeadlineExceeded
		}
	}
	_, err := client.Invoke(ctx, broker.Call{Verb: broker.VerbHostBaseline, OperationID: "blockcheck-host-baseline", Timeout: budget, Payload: struct{}{}}, &result)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	var rejection *broker.PublicError
	var networkError net.Error
	if errors.As(err, &rejection) && rejection.Code == broker.CodeDeadline || errors.As(err, &networkError) && networkError.Timeout() {
		return result, context.DeadlineExceeded
	}
	if err != nil || result.Namespace == 0 {
		return result, feature.ErrBaselineUnobservable
	}
	return result, nil
}

func (b hostBaseline) dialTarget(network string) func(context.Context, netip.AddrPort) (net.Conn, feature.SocketEvidence, error) {
	return func(ctx context.Context, target netip.AddrPort) (net.Conn, feature.SocketEvidence, error) {
		if !permitTarget(target.Addr()) {
			return nil, feature.SocketEvidence{}, feature.ErrTargetRejected
		}
		return b.dial(ctx, network, target)
	}
}

func (b hostBaseline) resolve(ctx context.Context, name string, family feature.Family, probe feature.Probe) (feature.Resolution, error) {
	if probe != feature.DNS {
		return feature.Resolution{}, feature.ErrResolverUnsupported
	}
	var (
		mu        sync.Mutex
		observed  feature.SocketEvidence
		uncertain bool
	)
	// Use the standard resolver's configured numeric nameserver. A local stub
	// would hide its own upstream socket; a lookup with no observed DNS dial
	// (for example from /etc/hosts) is not positive baseline DNS evidence.
	resolver := net.Resolver{PreferGo: true, StrictErrors: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		target, err := netip.ParseAddrPort(address)
		if err != nil || target.Port() != 53 {
			return nil, feature.ErrBaselineUnobservable
		}
		conn, observation, err := b.dial(ctx, network, target)
		mu.Lock()
		if !observation.OutsidePanel || observed.OutsidePanel && observation.Interface != observed.Interface {
			uncertain = true
		}
		observed = observation
		mu.Unlock()
		return conn, err
	}}
	lookupFamily := "ip"
	if family == feature.IPv4 {
		lookupFamily = "ip4"
	} else if family == feature.IPv6 {
		lookupFamily = "ip6"
	}
	addrs, err := resolver.LookupNetIP(ctx, lookupFamily, name+".")
	mu.Lock()
	defer mu.Unlock()
	if uncertain || !observed.OutsidePanel {
		return feature.Resolution{}, feature.ErrBaselineUnobservable
	}
	return feature.Resolution{Addresses: addrs, Context: "host-system-dns", Socket: observed}, err
}

func (b hostBaseline) dial(ctx context.Context, network string, target netip.AddrPort) (net.Conn, feature.SocketEvidence, error) {
	conn, evidence, err := b.path.Dial(ctx, network, target)
	return conn, feature.SocketEvidence{Interface: evidence.Interface, OutsidePanel: evidence.Observed}, blockCheckPathError(err)
}

func (b hostBaseline) echoICMP(ctx context.Context, addr netip.Addr) (feature.SocketEvidence, error) {
	if !permitTarget(addr) {
		return feature.SocketEvidence{}, feature.ErrTargetRejected
	}
	evidence, err := b.path.EchoICMP(ctx, addr)
	return feature.SocketEvidence{Interface: evidence.Interface, OutsidePanel: evidence.Observed}, blockCheckPathError(err)
}

func blockCheckPathError(err error) error {
	switch {
	case errors.Is(err, ordinarypath.ErrUnobservable):
		return feature.ErrBaselineUnobservable
	case errors.Is(err, ordinarypath.ErrTargetRejected):
		return feature.ErrTargetRejected
	case errors.Is(err, ordinarypath.ErrEchoUnavailable):
		return feature.ErrICMPEchoUnavailable
	case errors.Is(err, ordinarypath.ErrEchoNotSent):
		return feature.ErrICMPEchoNotSent
	default:
		return err
	}
}
