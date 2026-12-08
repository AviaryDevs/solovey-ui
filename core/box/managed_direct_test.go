package box

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestManagedDirectRetiresActiveSocketsAndInFlightSetup(t *testing.T) {
	fence := NewManagedDirect(nil)
	out := &managedDirectOutbound{gate: fence}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := out.dial(ctx, func(context.Context) (net.Conn, error) {
		t.Fatal("a pending generation began a dial")
		return nil, nil
	}); !errors.Is(err, ErrManagedDirectUnavailable) {
		t.Fatal(err)
	}
	if err := fence.Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(fence.Block)
	socket, peer := net.Pipe()
	defer peer.Close()
	conn, err := out.dial(ctx, func(context.Context) (net.Conn, error) { return socket, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	packet, _, err := out.listen(ctx, func(context.Context) (net.PacketConn, netip.Addr, error) {
		return udp, netip.Addr{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer packet.Close()
	started, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(release)
	result := make(chan error, 1)
	go func() {
		_, err := out.dial(ctx, func(setup context.Context) (net.Conn, error) {
			close(started)
			<-setup.Done()
			close(canceled)
			<-release
			return nil, setup.Err()
		})
		result <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	fence.Block()
	select {
	case <-canceled:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := fence.Open(); !errors.Is(err, ErrManagedDirectUnavailable) {
		t.Fatalf("reopened before the previous setup returned: %v", err)
	}
	if _, err := out.dial(ctx, func(context.Context) (net.Conn, error) {
		t.Fatal("a fenced generation began a dial")
		return nil, nil
	}); !errors.Is(err, ErrManagedDirectUnavailable) {
		t.Fatal(err)
	}
	release <- struct{}{}
	if err := fence.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != context.Canceled {
		t.Fatalf("setup ended with %v", err)
	}
	if _, err := peer.Read(make([]byte, 1)); err == nil {
		t.Fatal("connected TCP socket remained open")
	}
	if _, err := packet.WriteTo([]byte{1}, udp.LocalAddr()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("UDP socket remained open: %v", err)
	}
	if err := fence.Open(); err != nil {
		t.Fatal(err)
	}
	// A delayed Close from a retired borrower has no effect on the new epoch.
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.dial(ctx, func(context.Context) (net.Conn, error) { return nil, context.Canceled }); err != context.Canceled {
		t.Fatalf("replacement did not admit new setup: %v", err)
	}
}
