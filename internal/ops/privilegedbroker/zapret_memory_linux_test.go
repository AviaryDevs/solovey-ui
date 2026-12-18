//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-component-zapret/binding/engineinput"
	"github.com/AviaryDevs/solovey-platform/brokerstate"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

func TestZapretObservationDeadlineIsNotRetirement(t *testing.T) {
	const peerRevision = "panel-peer-revision"
	batchID := strings.Repeat("a", 64)
	payload, err := json.Marshal(zapretactivation.BatchIdentity{BatchID: batchID})
	if err != nil {
		t.Fatal(err)
	}
	path := &installedZapretPath{
		ctx: t.Context(), peer: peerRevision, uid: 988,
		grant:  zapretactivation.BatchGrant{BatchID: batchID},
		verify: func(context.Context) error { return context.DeadlineExceeded },
	}
	z := installedZapret{active: path}
	peer := PeerIdentity{Revision: peerRevision, UID: 988}
	request := Request{Payload: payload}
	_, err = z.observe(t.Context(), request, peer)
	var classified *PublicError
	if !errors.As(err, &classified) || classified.Code != CodeDeadline || z.active != path || path.ctx.Err() != nil {
		t.Fatalf("slow readiness probe was treated as generation retirement: active=%t, error=%v", z.active == path, err)
	}
	path.verify = func(context.Context) error { return nil }
	if _, err := z.observe(t.Context(), request, peer); err != nil {
		t.Fatalf("the same generation could not be observed again: %v", err)
	}
	peer.Revision = "another-generation"
	_, err = z.observe(t.Context(), request, peer)
	if !errors.As(err, &classified) || classified.Code != CodeFence {
		t.Fatalf("mismatched peer lost its fence: %v", err)
	}
}

func TestZapretListWorkspaceRefusalSurvivesBrokerResponse(t *testing.T) {
	reserve := engineinput.ReserveListWorkspace(t.Context(), func(context.Context) (engineinput.MemoryLimits, error) {
		return engineinput.MemoryLimits{Hard: engineinput.Headroom{Source: "broker cgroup v2 memory.max", Bytes: 2 * 7_639_040}}, nil
	})
	err := reserve(1_110_026, 30_002)
	if !errors.Is(err, engineinput.ErrListWorkspace) || !zapretCapacityFailure(err) {
		t.Fatalf("workspace refusal = %v", err)
	}
	code, detail := brokerstate.PublicFailure(Failure(CodeValidation, err.Error()))
	response := failureResponse(Request{}, code, detail)
	const want = "insufficient Zapret list workspace: broker cgroup v2 memory.max leaves 7639040 bytes; need 12720464 bytes"
	if response.Code != CodeValidation || response.Message != want {
		t.Fatalf("broker lost the available/required workspace: %+v", response)
	}
}

func TestZapretReplacementMemoryRefusalSurvivesBrokerResponse(t *testing.T) {
	for _, tc := range []struct {
		limits engineinput.MemoryLimits
		source string
	}{
		{engineinput.MemoryLimits{Hard: engineinput.Headroom{Source: "Host MemAvailable", Bytes: 4 << 20}}, "Host MemAvailable"},
		{engineinput.MemoryLimits{Throttle: engineinput.Headroom{Source: "broker cgroup v2 memory.high", Bytes: 3 << 20}}, "broker cgroup v2 memory.high"},
	} {
		err := engineinput.AdmitReplacement(tc.limits, 3<<20, nil, "", nil)
		if !errors.Is(err, engineinput.ErrMemoryBudget) || !zapretCapacityFailure(err) {
			t.Fatalf("replacement refusal = %v", err)
		}
		code, detail := brokerstate.PublicFailure(Failure(CodeValidation, err.Error()))
		if got := failureResponse(Request{}, code, detail); got.Code != CodeValidation || !strings.Contains(got.Message, tc.source) {
			t.Fatalf("broker hid the limiting resource: %+v", got)
		}
	}
}
