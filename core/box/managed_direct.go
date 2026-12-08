package box

import (
	"context"
	"errors"
	"io"
	"maps"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/direct"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

var ErrManagedDirectUnavailable = errors.New("the selected Direct outbound is waiting for Zapret recovery")

// ManagedDirect is the Core-side admission fence for a batch of selected
// local Direct outbounds. The broker still authorizes and marks each socket.
// Only the serialized Core lifecycle opens or closes the fence.
type ManagedDirect struct {
	paths map[string]string
	mu    sync.Mutex
	epoch *managedDirectEpoch
}

type managedDirectEpoch struct {
	ctx     context.Context
	cancel  context.CancelFunc
	drained chan struct{}
	active  int
}

func NewManagedDirect(paths map[string]string) *ManagedDirect {
	return &ManagedDirect{paths: maps.Clone(paths)}
}

func (g *ManagedDirect) Open() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if old := g.epoch; old != nil {
		if old.ctx.Err() == nil {
			return nil
		}
		if old.active != 0 {
			return ErrManagedDirectUnavailable
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.epoch = &managedDirectEpoch{ctx: ctx, cancel: cancel, drained: make(chan struct{})}
	return nil
}

func (g *ManagedDirect) Block() {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if old := g.epoch; old != nil && old.ctx.Err() == nil {
		old.cancel()
		if old.active == 0 {
			close(old.drained)
		}
	}
}

// Drain waits for attempts and sockets from the fenced epoch. The broker
// separately proves kernel retirement, including orphaned and raced sockets.
func (g *ManagedDirect) Drain(ctx context.Context) error {
	g.mu.Lock()
	epoch := g.epoch
	g.mu.Unlock()
	if epoch == nil {
		return ctx.Err()
	}
	select {
	case <-epoch.drained:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// A dial admitted just before Block either aborts during setup or closes its
// actual native socket. Recovery also requires the broker's kernel drain proof.
func (g *ManagedDirect) begin(ctx context.Context) (context.Context, *managedDirectEpoch, func(), error) {
	g.mu.Lock()
	epoch := g.epoch
	if epoch == nil || epoch.ctx.Err() != nil {
		g.mu.Unlock()
		return nil, nil, nil, ErrManagedDirectUnavailable
	}
	epoch.active++
	g.mu.Unlock()
	setup, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(epoch.ctx, cancel)
	if epoch.ctx.Err() != nil {
		cancel()
	}
	return setup, epoch, func() { stop(); cancel() }, nil
}

func (g *ManagedDirect) finish(epoch *managedDirectEpoch) {
	g.mu.Lock()
	defer g.mu.Unlock()
	epoch.active--
	if epoch.active == 0 && epoch.ctx.Err() != nil {
		close(epoch.drained)
	}
}

func (g *ManagedDirect) watch(epoch *managedDirectEpoch, socket io.Closer) (func() error, error) {
	closeSocket := sync.OnceValue(func() error {
		if epoch.ctx.Err() != nil {
			// A failed generation cannot finish a graceful TCP close on
			// its retired packet path. Abort live TCP sockets before they
			// turn into kernel orphans; do not skip the broker's drain.
			if reader, ok := socket.(io.Reader); ok {
				if tcp, ok := N.CastReader[*net.TCPConn](reader); ok {
					_ = tcp.SetLinger(0)
				}
			}
		}
		err := socket.Close()
		g.finish(epoch)
		return err
	})
	stop := context.AfterFunc(epoch.ctx, func() { _ = closeSocket() })
	closeAndUnregister := func() error {
		stop()
		return closeSocket()
	}
	if epoch.ctx.Err() != nil {
		_ = closeAndUnregister()
		return nil, ErrManagedDirectUnavailable
	}
	return closeAndUnregister, nil
}

type managedDirectRegistry struct {
	adapter.OutboundRegistry
	gate *ManagedDirect
}

func (r managedDirectRegistry) CreateOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag, kind string, options any) (adapter.Outbound, error) {
	path := r.gate.paths[tag]
	if path == "" {
		return r.OutboundRegistry.CreateOutbound(ctx, router, logger, tag, kind, options)
	}
	opts, ok := options.(*option.DirectOutboundOptions)
	if kind != C.TypeDirect || !ok || opts == nil || opts.ProtectPath != path || opts.Detour != "" {
		return nil, ErrManagedDirectUnavailable
	}
	outbound, err := r.OutboundRegistry.CreateOutbound(ctx, router, logger, tag, kind, options)
	if err != nil {
		return nil, err
	}
	native, ok := outbound.(*direct.Outbound)
	if !ok {
		return nil, ErrManagedDirectUnavailable
	}
	return &managedDirectOutbound{Outbound: native, gate: r.gate}, nil
}

// Both providers retain their native Direct settings, dependencies, lifecycle
// and interface selection. Only the TCP/UDP socket lifetime is fenced here.
type managedDirectOutbound struct {
	*direct.Outbound
	gate *ManagedDirect
}

func (o *managedDirectOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return o.dial(ctx, func(ctx context.Context) (net.Conn, error) {
		return o.Outbound.DialContext(ctx, network, destination)
	})
}

func (o *managedDirectOutbound) DialParallel(ctx context.Context, network string, destination M.Socksaddr, addresses []netip.Addr) (net.Conn, error) {
	return o.dial(ctx, func(ctx context.Context) (net.Conn, error) {
		return o.Outbound.DialParallel(ctx, network, destination, addresses)
	})
}

func (o *managedDirectOutbound) DialParallelNetwork(ctx context.Context, network string, destination M.Socksaddr, addresses []netip.Addr, strategy *C.NetworkStrategy, interfaces, fallback []C.InterfaceType, delay time.Duration) (net.Conn, error) {
	return o.dial(ctx, func(ctx context.Context) (net.Conn, error) {
		return o.Outbound.DialParallelNetwork(ctx, network, destination, addresses, strategy, interfaces, fallback, delay)
	})
}

func (o *managedDirectOutbound) dial(ctx context.Context, open func(context.Context) (net.Conn, error)) (net.Conn, error) {
	ctx, epoch, end, err := o.gate.begin(ctx)
	if err != nil {
		return nil, err
	}
	conn, err := open(ctx)
	end()
	if err != nil {
		o.gate.finish(epoch)
		return nil, err
	}
	closeSocket, err := o.gate.watch(epoch, conn)
	if err != nil {
		return nil, err
	}
	return &managedDirectConn{Conn: conn, closeSocket: closeSocket}, nil
}

func (o *managedDirectOutbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	conn, _, err := o.listen(ctx, func(ctx context.Context) (net.PacketConn, netip.Addr, error) {
		conn, err := o.Outbound.ListenPacket(ctx, destination)
		return conn, netip.Addr{}, err
	})
	return conn, err
}

func (o *managedDirectOutbound) ListenSerialNetworkPacket(ctx context.Context, destination M.Socksaddr, addresses []netip.Addr, strategy *C.NetworkStrategy, interfaces, fallback []C.InterfaceType, delay time.Duration) (net.PacketConn, netip.Addr, error) {
	return o.listen(ctx, func(ctx context.Context) (net.PacketConn, netip.Addr, error) {
		return o.Outbound.ListenSerialNetworkPacket(ctx, destination, addresses, strategy, interfaces, fallback, delay)
	})
}

func (o *managedDirectOutbound) listen(ctx context.Context, open func(context.Context) (net.PacketConn, netip.Addr, error)) (net.PacketConn, netip.Addr, error) {
	ctx, epoch, end, err := o.gate.begin(ctx)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	conn, address, err := open(ctx)
	end()
	if err != nil {
		o.gate.finish(epoch)
		return nil, netip.Addr{}, err
	}
	closeSocket, err := o.gate.watch(epoch, conn)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	return &managedDirectPacket{PacketConn: conn, closeSocket: closeSocket}, address, nil
}

type managedDirectConn struct {
	net.Conn
	closeSocket func() error
}

func (c *managedDirectConn) Upstream() any     { return c.Conn }
func (c *managedDirectConn) Close() error      { return c.closeSocket() }
func (c *managedDirectConn) CloseRead() error  { return N.CloseRead(c.Conn) }
func (c *managedDirectConn) CloseWrite() error { return N.CloseWrite(c.Conn) }

type managedDirectPacket struct {
	net.PacketConn
	closeSocket func() error
}

func (c *managedDirectPacket) Upstream() any { return c.PacketConn }
func (c *managedDirectPacket) Close() error  { return c.closeSocket() }
