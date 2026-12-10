//go:build linux

package box

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestManagedDirectAbortsOnlyFencedTCP(t *testing.T) {
	for _, test := range []struct {
		name    string
		blocked bool
		want    error
	}{
		{"ordinary close", false, io.EOF},
		{"failed generation", true, unix.ECONNRESET},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			deadline, _ := ctx.Deadline()
			_ = listener.SetDeadline(deadline)
			gate := NewManagedDirect(nil)
			defer gate.Block()
			if err := gate.Open(); err != nil {
				t.Fatal(err)
			}
			out := &managedDirectOutbound{gate: gate}
			conn, err := out.dial(ctx, func(ctx context.Context) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp4", listener.Addr().String())
			})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			peer, err := listener.AcceptTCP()
			if err != nil {
				t.Fatal(err)
			}
			defer peer.Close()
			_ = peer.SetReadDeadline(deadline)
			if test.blocked {
				gate.Block()
				if err := gate.Drain(ctx); err != nil {
					t.Fatal(err)
				}
			} else if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := peer.Read(make([]byte, 1)); !errors.Is(err, test.want) {
				t.Fatalf("peer read returned %v, want %v", err, test.want)
			}
		})
	}
}
