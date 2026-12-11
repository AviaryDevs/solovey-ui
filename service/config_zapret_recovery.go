package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/AviaryDevs/solovey-backend/realtime"
	"github.com/AviaryDevs/solovey-host/network/intent"
	corebox "github.com/AviaryDevs/solovey-runtime/core/box"
	broker "github.com/AviaryDevs/solovey-ui/internal/ops/privilegedbroker"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

// Recovery runs under the existing Core lifecycle lock and is called by its
// health job. Configuration, provider selection and ordinary flows stay live.
type managedZapretRecovery struct {
	request   zapretactivation.BatchRequest
	bindings  []zapretactivation.Grant
	tags      []string
	fence     *corebox.ManagedDirect
	degraded  bool
	nextRetry time.Time
}

func newManagedZapretFence(request zapretactivation.BatchRequest) (*managedZapretRecovery, error) {
	if !request.AllowsManagedLocalDirect() {
		return nil, errors.New("invalid managed Zapret scope")
	}
	r := &managedZapretRecovery{request: request, tags: make([]string, len(request.Bindings))}
	paths := make(map[string]string, len(request.Bindings))
	for i, binding := range request.Bindings {
		path := zapretactivation.ManagedSocketPath(request.ManagedEndpoint(i))
		if path == "" || binding.OutboundRef == "" || paths[binding.OutboundRef] != "" || !zapretactivation.ValidDigest(binding.OutboundRevision) {
			return nil, errors.New("invalid managed Zapret binding address")
		}
		r.tags[i] = binding.OutboundRef
		paths[binding.OutboundRef] = path
	}
	r.fence = corebox.NewManagedDirect(paths)
	return r, nil
}

func newManagedZapretRecovery(request zapretactivation.BatchRequest, grant zapretactivation.BatchGrant) (*managedZapretRecovery, error) {
	if grant.Policy == "" && !request.RequireManaged {
		for _, g := range grant.Bindings {
			if g.ManagedEndpoint != "" {
				return nil, errors.New("managed Zapret endpoint without its recovery policy")
			}
		}
		return nil, nil
	}
	r, err := newManagedZapretFence(request)
	if err != nil {
		return nil, err
	}
	if err := r.acceptGrant(grant); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *managedZapretRecovery) acceptGrant(grant zapretactivation.BatchGrant) error {
	if grant.Policy != intent.ZapretManagedLocalDirect || grant.BatchID != r.request.BatchID || grant.TUN != nil ||
		len(grant.Bindings) != len(r.request.Bindings) {
		return errors.New("invalid managed Zapret grant")
	}
	previous := make(map[string]bool, len(r.bindings))
	for _, binding := range r.bindings {
		previous[binding.Generation] = true
	}
	seen := make(map[string]bool, len(grant.Bindings))
	for i, binding := range grant.Bindings {
		if _, ok := binding.ProtectPath(r.request.Bindings[i]); !ok || binding.ManagedEndpoint != r.request.ManagedEndpoint(i) || seen[binding.Generation] || previous[binding.Generation] {
			return errors.New("managed Zapret grant changed the binding or reused a generation")
		}
		if len(r.bindings) != 0 && binding.StrategyRevision != r.bindings[i].StrategyRevision {
			return errors.New("managed Zapret grant changed the strategy revision")
		}
		if raw := r.request.Definitions[binding.StrategyRef]; raw != nil {
			var definition struct{ Revision string }
			if json.Unmarshal(raw, &definition) != nil || definition.Revision != binding.StrategyRevision {
				return errors.New("managed Zapret grant does not match the selected strategy definition")
			}
		}
		seen[binding.Generation] = true
	}
	r.bindings = grant.Bindings
	return nil
}

func (r *managedZapretRecovery) observe(ctx context.Context, invoke zapretBrokerCall) ([]zapretactivation.AppliedBinding, error) {
	var applied []zapretactivation.AppliedBinding
	err := invoke(ctx, broker.Call{Verb: broker.VerbZapretObserve, OperationID: "zapret-observe", Timeout: 3 * time.Second,
		Payload: zapretactivation.BatchIdentity{BatchID: r.request.BatchID}}, &applied)
	if err != nil {
		return nil, err
	}
	if len(applied) != len(r.bindings) {
		return nil, errors.New("managed Zapret observation is incomplete")
	}
	for i, binding := range r.bindings {
		if !binding.Request.Equal(applied[i].Request) || binding.StrategyRevision != applied[i].StrategyRevision || binding.Generation != applied[i].Generation || applied[i].Queue == 0 {
			return nil, errors.New("managed Zapret observation belongs to another binding")
		}
	}
	return applied, nil
}

func (r *managedZapretRecovery) block() {
	r.fence.Block()
	if !r.degraded {
		r.degraded = true
		realtime.Publish(realtime.TopicCoreState, map[string]any{"warning": "zapret_degraded"})
	}
}

func (r *managedZapretRecovery) confirm(ctx context.Context, invoke zapretBrokerCall) error {
	if _, err := r.observe(ctx, invoke); err != nil {
		return err
	}
	err := invoke(ctx, broker.Call{Verb: broker.VerbZapretConfirm, OperationID: "zapret-confirm", Timeout: 3 * time.Second,
		Payload: zapretactivation.ManagedCommit{BatchID: r.request.BatchID, Generation: r.bindings[0].Generation}}, nil)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.fence.Open()
}

// Keep a receipt for any acquire that may have reached the broker. Losing a
// release response leaves the receipt in place for an idempotent retry.
func (r *Runtime) releaseManagedZapret(ctx context.Context, invoke zapretBrokerCall) error {
	if r.zapretBatch == "" {
		return nil
	}
	err := invoke(ctx, broker.Call{Verb: broker.VerbZapretRelease, OperationID: "zapret-recover-retire", Timeout: 5 * time.Second,
		Payload: zapretactivation.Retirement{BatchID: r.zapretBatch, Policy: intent.ZapretManagedLocalDirect}}, nil)
	if err == nil {
		r.zapretBatch = ""
	}
	return err
}

func (r *Runtime) reconcileManagedZapret(ctx context.Context, ready func() bool, invoke zapretBrokerCall) error {
	recovery := r.zapretRecovery
	if recovery == nil {
		return nil
	}
	componentReady := ready()
	if !componentReady {
		recovery.block()
	}
	if !recovery.degraded {
		if _, err := recovery.observe(ctx, invoke); err == nil {
			return nil
		}
		recovery.block()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if (!componentReady && r.zapretBatch == "") || time.Now().Before(recovery.nextRetry) {
		return nil
	}
	recovery.nextRetry = time.Now().Add(defaultCoreStartCooldown)
	// Join the local teardown before asking the broker to prove kernel drain.
	drain, stop := context.WithTimeout(ctx, 3*time.Second)
	err := recovery.fence.Drain(drain)
	stop()
	if err != nil {
		return fmt.Errorf("managed Zapret Direct is still draining: %w", err)
	}
	if err := r.releaseManagedZapret(ctx, invoke); err != nil {
		return err
	}
	if !componentReady || !ready() {
		return nil
	}
	request := recovery.request
	request.RequireManaged = true
	if len(recovery.bindings) != 0 {
		request.Recovery = make([]zapretactivation.ManagedBindingIdentity, len(recovery.bindings))
		for i, binding := range recovery.bindings {
			request.Recovery[i] = zapretactivation.ManagedBindingIdentity{Endpoint: binding.ManagedEndpoint, StrategyRevision: binding.StrategyRevision}
		}
	}
	var grant zapretactivation.BatchGrant
	r.zapretBatch = request.BatchID
	err = invoke(ctx, broker.Call{Verb: broker.VerbZapretAcquire, OperationID: "zapret-recover-acquire", Timeout: 10 * time.Second,
		Payload: request}, &grant)
	if err != nil {
		err = handleZapretBrokerFailure(err, &r.zapretBatch)
	} else if err = recovery.acceptGrant(grant); err == nil {
		if ready() {
			err = recovery.confirm(ctx, invoke)
		} else {
			err = errors.New("the Zapret component stopped during recovery")
		}
	}
	if err != nil {
		return errors.Join(fmt.Errorf("managed Zapret recovery was not confirmed: %w", err), r.releaseManagedZapret(context.WithoutCancel(ctx), invoke))
	}
	recovery.degraded = false
	recovery.nextRetry = time.Time{}
	realtime.Publish(realtime.TopicCoreState, map[string]any{"state": "running"})
	return nil
}
