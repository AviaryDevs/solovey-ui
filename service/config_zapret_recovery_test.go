package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-host/network/intent"
	corebox "github.com/AviaryDevs/solovey-runtime/core/box"
	dbsqlite "github.com/AviaryDevs/solovey-ui/database/sqlite"
	"github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
	broker "github.com/AviaryDevs/solovey-ui/internal/ops/privilegedbroker"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	M "github.com/sagernet/sing/common/metadata"
)

func managedZapretFixture(t *testing.T) (zapretactivation.BatchRequest, zapretactivation.BatchGrant) {
	t.Helper()
	binding := zapretactivation.Request{OutboundRef: "selected", StrategyRef: "local", OutboundRevision: strings.Repeat("a", 64)}
	request := zapretactivation.BatchRequest{BatchID: strings.Repeat("b", 64), Validation: zapretactivation.Validation{Bindings: []zapretactivation.Request{binding}}}
	return request, zapretactivation.BatchGrant{BatchID: request.BatchID, Policy: intent.ZapretManagedLocalDirect, Bindings: []zapretactivation.Grant{{
		Request: binding, ManagedEndpoint: request.ManagedEndpoint(0), Generation: strings.Repeat("d", 64), StrategyRevision: strings.Repeat("e", 64),
	}}}
}

func TestManagedZapretRecoveryFencesAndDrainsBeforePublishing(t *testing.T) {
	request, original := managedZapretFixture(t)
	recovery, err := newManagedZapretRecovery(request, original)
	if err != nil {
		t.Fatal(err)
	}
	if err := recovery.fence.Open(); err != nil {
		t.Fatal(err)
	}
	r := &Runtime{zapretBatch: request.BatchID, zapretRecovery: recovery}
	var steps []string
	var retired, acquired bool
	invoke := func(_ context.Context, call broker.Call, dst any) error {
		steps = append(steps, string(call.Verb))
		switch call.Verb {
		case broker.VerbZapretObserve:
			if !acquired {
				return broker.Failure(broker.CodeFence, "queue lost")
			}
			*dst.(*[]zapretactivation.AppliedBinding) = []zapretactivation.AppliedBinding{{
				Request: request.Bindings[0], StrategyRevision: original.Bindings[0].StrategyRevision, Queue: 42, Generation: strings.Repeat("f", 64),
			}}
		case broker.VerbZapretRelease:
			if call.Payload.(zapretactivation.Retirement).Policy != intent.ZapretManagedLocalDirect {
				t.Fatal("missing policy")
			}
			if !recovery.degraded {
				t.Fatal("retirement preceded degradation")
			}
			retired = true
		case broker.VerbZapretAcquire:
			if !retired {
				t.Fatal("acquire before confirmed drain")
			}
			replay := call.Payload.(zapretactivation.BatchRequest)
			if !replay.RequireManaged || replay.BatchID != request.BatchID || len(replay.Recovery) != 1 || replay.Recovery[0].Endpoint != original.Bindings[0].ManagedEndpoint {
				t.Fatalf("binding changed: %#v", replay)
			}
			acquired = true
			grant := original
			grant.Bindings = append([]zapretactivation.Grant(nil), original.Bindings...)
			grant.Bindings[0].Generation = strings.Repeat("f", 64)
			*dst.(*zapretactivation.BatchGrant) = grant
		case broker.VerbZapretConfirm:
			if want := (zapretactivation.ManagedCommit{BatchID: request.BatchID, Generation: strings.Repeat("f", 64)}); call.Payload != want {
				t.Fatalf("confirmation=%+v, want=%+v", call.Payload, want)
			}
		default:
			t.Fatalf("unexpected operation %s", call.Verb)
		}
		return nil
	}
	if err := r.reconcileManagedZapret(t.Context(), func() bool { return true }, invoke); err != nil {
		t.Fatal(err)
	}
	want := []string{string(broker.VerbZapretObserve), string(broker.VerbZapretRelease), string(broker.VerbZapretAcquire), string(broker.VerbZapretObserve), string(broker.VerbZapretConfirm)}
	if !reflect.DeepEqual(steps, want) || r.zapretRecovery != recovery || recovery.degraded || recovery.bindings[0].Generation != strings.Repeat("f", 64) {
		t.Fatalf("steps=%v, want=%v", steps, want)
	}
}

func TestManagedZapretRecoveryDoesNotOpenAfterUnconfirmedRetirement(t *testing.T) {
	request, grant := managedZapretFixture(t)
	recovery, err := newManagedZapretRecovery(request, grant)
	if err != nil {
		t.Fatal(err)
	}
	r := &Runtime{zapretBatch: request.BatchID, zapretRecovery: recovery}
	calls := 0
	invoke := func(_ context.Context, call broker.Call, _ any) error {
		calls++
		if call.Verb == broker.VerbZapretAcquire {
			t.Fatal("acquired after ambiguous failure")
		}
		return io.ErrUnexpectedEOF
	}
	if err := r.reconcileManagedZapret(t.Context(), func() bool { return true }, invoke); err == nil || !recovery.degraded || calls != 2 {
		t.Fatalf("calls=%d, err=%v, degraded=%v", calls, err, recovery.degraded)
	}
	if err := r.reconcileManagedZapret(t.Context(), func() bool { return true }, invoke); err != nil || calls != 2 {
		t.Fatalf("unbounded retry: calls=%d, err=%v", calls, err)
	}
}

func TestManagedZapretInitialConfirmFailsClosed(t *testing.T) {
	s, core := maintenanceFixture(t)
	row := model.Outbound{Tag: "selected", Type: "direct", Options: json.RawMessage(`{"zapret":{"outboundRef":"selected","enabled":true,"strategyRef":"local"}}`)}
	if err := dbsqlite.DB().Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	var confirms int
	var batch zapretactivation.BatchGrant
	invoke := func(_ context.Context, call broker.Call, dst any) error {
		switch call.Verb {
		case broker.VerbZapretAcquire:
			request := call.Payload.(zapretactivation.BatchRequest)
			_, fixture := managedZapretFixture(t)
			fixture.BatchID = request.BatchID
			fixture.Bindings[0].Request = request.Bindings[0]
			fixture.Bindings[0].ManagedEndpoint = request.ManagedEndpoint(0)
			batch = fixture
			*dst.(*zapretactivation.BatchGrant) = batch
		case broker.VerbZapretObserve:
			g := batch.Bindings[0]
			*dst.(*[]zapretactivation.AppliedBinding) = []zapretactivation.AppliedBinding{{
				Request: g.Request, StrategyRevision: g.StrategyRevision, Generation: g.Generation, Queue: 42,
			}}
		case broker.VerbZapretConfirm:
			confirms++
			return io.ErrUnexpectedEOF
		default:
			t.Fatalf("unexpected broker operation %s", call.Verb)
		}
		return nil
	}
	err := s.startCoreWithZapretBrokerLocked(t.Context(), true, func() bool { return true }, invoke, nil)
	if !errors.Is(err, io.ErrUnexpectedEOF) || confirms != 1 || !core.IsRunning() || !s.Runtime.zapretRecovery.degraded {
		t.Fatalf("Core or managed admission state lost after ambiguous confirmation: confirms=%d err=%v", confirms, err)
	}
	if conn, err := core.DialOutbound(t.Context(), "selected", "tcp", M.ParseSocksaddr("127.0.0.1:1")); !errors.Is(err, corebox.ErrManagedDirectUnavailable) {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatalf("initial managed Direct escaped its closed fence: %v", err)
	}
}

func TestManagedZapretColdStartKeepsOrdinaryDirectAndAllowsOff(t *testing.T) {
	s, core := maintenanceFixture(t)
	row := model.Outbound{Tag: "selected", Type: "direct", Options: json.RawMessage(`{"zapret":{"outboundRef":"selected","enabled":true,"strategyRef":"local"}}`)}
	ordinary := model.Outbound{Tag: "ordinary", Type: "direct"}
	if err := dbsqlite.DB().Create(&[]model.Outbound{row, ordinary}).Error; err != nil {
		t.Fatal(err)
	}
	// The component has not entered its running lifecycle. No acquire was
	// attempted and no release must be sent for the provisional addresses.
	unexpected := func(_ context.Context, call broker.Call, _ any) error {
		t.Fatalf("unexpected broker operation %s", call.Verb)
		return nil
	}
	err := s.startCoreWithZapretBrokerLocked(t.Context(), true, func() bool { return false }, unexpected, func() bool { return true })
	if !errors.Is(err, outbounds.ErrZapretPacketPathUnqualified) || !core.IsRunning() {
		t.Fatalf("core failed to start with a closed binding: %v", err)
	}
	r := s.Runtime
	recovery := r.zapretRecovery
	if recovery == nil || !recovery.degraded || len(recovery.bindings) != 0 || r.zapretBatch != "" {
		t.Fatalf("incorrect provisional state: recovery=%+v batch=%q", recovery, r.zapretBatch)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	addr := M.ParseSocksaddr(listener.Addr().String())
	if conn, err := core.DialOutbound(t.Context(), "selected", "tcp", addr); !errors.Is(err, corebox.ErrManagedDirectUnavailable) {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatalf("selected Direct escaped the fence: %v", err)
	}
	conn, err := core.DialOutbound(t.Context(), "ordinary", "tcp", addr)
	if err != nil {
		t.Fatalf("ordinary Direct is unavailable: %v", err)
	}
	_ = conn.Close()
	if err := r.retireZapretBatchWith(unexpected); err != nil || r.zapretRecovery != nil {
		t.Fatalf("cannot turn off a binding without a receipt: %v", err)
	}
}

func TestManagedZapretRecoveryRetainsAmbiguousReceipts(t *testing.T) {
	for _, loss := range []broker.Verb{broker.VerbZapretAcquire, broker.VerbZapretConfirm} {
		t.Run(string(loss), func(t *testing.T) {
			request, grant := managedZapretFixture(t)
			fenced, err := newManagedZapretFence(request)
			if err != nil {
				t.Fatal(err)
			}
			fenced.block()
			r := &Runtime{zapretRecovery: fenced}
			var calls []broker.Verb
			var attempts, releases int
			invoke := func(_ context.Context, call broker.Call, dst any) error {
				calls = append(calls, call.Verb)
				switch call.Verb {
				case broker.VerbZapretAcquire:
					attempts++
					q := call.Payload.(zapretactivation.BatchRequest)
					if !q.RequireManaged || q.BatchID != request.BatchID || r.zapretBatch != request.BatchID {
						t.Fatal("an acquire must be recorded before invoking the broker")
					}
					if attempts == 1 && loss == broker.VerbZapretAcquire {
						return io.ErrUnexpectedEOF
					}
					if attempts == 2 {
						grant.Bindings[0].Generation = strings.Repeat("f", 64)
						if loss == broker.VerbZapretConfirm && (len(q.Recovery) != 1 || q.Recovery[0].StrategyRevision != grant.Bindings[0].StrategyRevision) {
							t.Fatal("retry lost the last verified strategy revision")
						}
					}
					result := grant
					result.Bindings = append([]zapretactivation.Grant(nil), grant.Bindings...)
					*dst.(*zapretactivation.BatchGrant) = result
				case broker.VerbZapretObserve:
					g := grant.Bindings[0]
					*dst.(*[]zapretactivation.AppliedBinding) = []zapretactivation.AppliedBinding{{Request: g.Request, StrategyRevision: g.StrategyRevision, Generation: g.Generation, Queue: 42}}
				case broker.VerbZapretConfirm:
					if attempts == 1 && loss == broker.VerbZapretConfirm {
						return io.ErrUnexpectedEOF
					}
				case broker.VerbZapretRelease:
					if call.Payload != (zapretactivation.Retirement{BatchID: request.BatchID, Policy: intent.ZapretManagedLocalDirect}) {
						t.Fatalf("retirement targets a different receipt: %+v", call.Payload)
					}
					releases++
					if releases == 1 {
						return io.ErrUnexpectedEOF
					}
				default:
					t.Fatalf("unexpected operation %s", call.Verb)
				}
				return nil
			}
			if err := r.reconcileManagedZapret(t.Context(), func() bool { return true }, invoke); !errors.Is(err, io.ErrUnexpectedEOF) || !fenced.degraded || r.zapretBatch != request.BatchID || calls[0] != broker.VerbZapretAcquire {
				t.Fatalf("lost reply was not fenced: calls=%v err=%v batch=%q", calls, err, r.zapretBatch)
			}
			prior := len(calls)
			fenced.nextRetry = time.Time{}
			if err := r.reconcileManagedZapret(t.Context(), func() bool { return true }, invoke); err != nil || fenced.degraded || attempts != 2 {
				t.Fatalf("retry did not establish a replacement: calls=%v err=%v", calls, err)
			}
			want := []broker.Verb{broker.VerbZapretRelease, broker.VerbZapretAcquire, broker.VerbZapretObserve, broker.VerbZapretConfirm}
			if !reflect.DeepEqual(calls[prior:], want) {
				t.Fatalf("retry calls=%v want=%v", calls[prior:], want)
			}
		})
	}
}
