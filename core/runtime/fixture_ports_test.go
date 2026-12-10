package runtime

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
)

func loopbackTCPUDPPort(t *testing.T) int {
	t.Helper()
	port, err := findLoopbackTCPUDPPort(probeFixturePort)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func probeFixturePort(network, address string) (io.Closer, int, error) {
	if network == "tcp" {
		socket, err := net.Listen(network, address)
		if err != nil {
			return nil, 0, err
		}
		return socket, socket.Addr().(*net.TCPAddr).Port, nil
	}
	socket, err := net.ListenPacket(network, address)
	if err != nil {
		return nil, 0, err
	}
	return socket, socket.LocalAddr().(*net.UDPAddr).Port, nil
}

func findLoopbackTCPUDPPort(bind func(string, string) (io.Closer, int, error)) (int, error) {
	tcp, udp, port, err := reserveLoopbackTCPUDPPort(bind)
	if err != nil {
		return 0, err
	}
	_ = tcp.Close()
	_ = udp.Close()
	return port, nil
}

func reserveLoopbackTCPUDPPort(bind func(string, string) (io.Closer, int, error)) (tcp, udp io.Closer, port int, err error) {
	var last error
	// TCP and UDP have independent ephemeral allocators and exclusion ranges.
	// Sample both while requiring each candidate to bind both protocols. Keep
	// the original finite probe budget and hold the first socket until the
	// second bind completes.
	for attempt := range 32 {
		first, second := "tcp", "udp"
		if attempt%2 != 0 {
			first, second = second, first
		}
		socket, port, err := bind(first, "127.0.0.1:0")
		if err != nil {
			last = fmt.Errorf("%s allocator: %w", first, err)
			continue
		}
		address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		other, _, err := bind(second, address)
		if err == nil {
			if first == "tcp" {
				return socket, other, port, nil
			}
			return other, socket, port, nil
		}
		_ = socket.Close()
		last = fmt.Errorf("%s %s after %s allocation: %w", second, address, first, err)
	}
	return nil, nil, 0, fmt.Errorf("no loopback port available for both TCP and UDP after 32 probes: %w", last)
}

type portProbeSocket struct{ closed bool }

func (s *portProbeSocket) Close() error { s.closed = true; return nil }

func TestLoopbackTCPUDPPortUsesBothTransportAllocators(t *testing.T) {
	denied := errors.New("UDP range excludes TCP allocator candidate")
	var sockets []*portProbeSocket
	var calls []string
	bind := func(network, address string) (io.Closer, int, error) {
		calls = append(calls, network+" "+address)
		if network == "udp" && address == "127.0.0.1:50001" {
			return nil, 0, denied
		}
		socket := &portProbeSocket{}
		sockets = append(sockets, socket)
		if network == "tcp" && address == "127.0.0.1:0" {
			return socket, 50001, nil
		}
		return socket, 50002, nil
	}
	port, err := findLoopbackTCPUDPPort(bind)
	if err != nil || port != 50002 {
		t.Fatalf("available dual-protocol port was missed: %d %v", port, err)
	}
	if strings.Join(calls, ",") != "tcp 127.0.0.1:0,udp 127.0.0.1:50001,udp 127.0.0.1:0,tcp 127.0.0.1:50002" {
		t.Fatalf("both allocators were not independently probed: %v", calls)
	}
	for _, socket := range sockets {
		if !socket.closed {
			t.Fatal("port probe leaked a socket")
		}
	}
}

func TestLoopbackTCPUDPPortRequiresBothProtocolsAndReportsBindFailure(t *testing.T) {
	denied := errors.New("TCP bind denied")
	allocations := 0
	var sockets []*portProbeSocket
	bind := func(network, address string) (io.Closer, int, error) {
		if address == "127.0.0.1:0" {
			allocations++
		}
		if network == "tcp" {
			return nil, 0, denied
		}
		socket := &portProbeSocket{}
		sockets = append(sockets, socket)
		return socket, 50002, nil
	}
	port, err := findLoopbackTCPUDPPort(bind)
	if port != 0 || !errors.Is(err, denied) || allocations != 32 {
		t.Fatalf("one protocol gained dual-protocol admission or lost bounds: %d %v %d", port, err, allocations)
	}
	if !strings.Contains(err.Error(), "tcp") {
		t.Fatal("bind diagnostic lost its protocol")
	}
	for _, socket := range sockets {
		if !socket.closed {
			t.Fatal("failed probe leaked a socket")
		}
	}
}
