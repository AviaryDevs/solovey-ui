//go:build linux

package privilegedbroker

import (
	"encoding/binary"
	"errors"
	"os"
	"testing"
	"time"
)

func TestCredentialFrameUsesStrictRequestDecoder(t *testing.T) {
	for _, test := range []struct{ name, body string }{
		{"invalid_json", "{"},
		{"unknown_member", `{"secret":"not for diagnostics"}`},
		{"duplicate_member", `{"role":"panel","role":"panel"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, reason, _, _ := invalidRequestDiagnostic(t, test.body)
			if reason != "frame_decode_invalid" {
				t.Fatalf("strict decoder lost the rejection: %q", reason)
			}
		})
	}
}

func TestReceiveDiagnosticsAreClosedAndRetained(t *testing.T) {
	owner, reason, stage, errno := invalidRequestDiagnostic(t, `{"secret":"not for diagnostics"}`)
	if owner != "broker_transport" || reason != "frame_decode_invalid" || stage != "request_receive" || errno != "" {
		t.Fatalf("receive diagnostics escaped the closed vocabulary: %q %q %q %q", owner, reason, stage, errno)
	}
	ring, err := openRecentDiagnosticRingAt(diagnosticFixtureRoot(t), uint32(os.Geteuid()))
	if err != nil {
		t.Fatal(err)
	}
	err = ring.Record(DiagnosticEvent{Timestamp: time.Now(), Operation: "invalid", HandlerOwner: owner, HandlerReason: reason, HandlerStage: stage, HandlerErrno: errno})
	if err != nil {
		t.Fatal(err)
	}
	if len(ring.records) != 1 || ring.records[0].Reason != "frame_decode_invalid" {
		t.Fatal("receive failure missing from recent ring")
	}
}

func invalidRequestDiagnostic(t *testing.T, body string) (owner, reason, stage, errno string) {
	t.Helper()
	frame := make([]byte, 4+len(body))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(body)))
	copy(frame[4:], body)
	server, client := unixConnectionPair(t)
	defer server.Close()
	defer client.Close()
	if err := preparePeerConnection(server); err != nil {
		t.Fatal(err)
	}
	if err := server.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Write(frame); err != nil {
		t.Fatal(err)
	}
	var request Request
	writer, err := readPeerRequest(server, &request, MaxRequestBytes)
	var diagnostic handlerDiagnosticError
	if writer != (WriterCredentials{}) || !errors.As(err, &diagnostic) {
		t.Fatalf("invalid request admitted or rejection lost its diagnostic: writer=%+v err=%v", writer, err)
	}
	owner, reason, stage, errno, _ = diagnostic.BrokerDiagnostic()
	return
}
