package coreinboundcontrol

import (
	"context"
	"crypto/rand"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/core/localproxyprobe"
	componenthealth "github.com/AviaryDevs/solovey-ui/componenthost/health"
	hostresources "github.com/AviaryDevs/solovey-ui/componenthost/resources"
)

type LocalProxyProbeProviderV1 struct {
	control    *Service
	instance   string
	generation atomic.Uint64
}

func NewLocalProxyProbeProviderV1(control *Service) *LocalProxyProbeProviderV1 {
	seed := make([]byte, 16)
	if _, err := rand.Read(seed); err != nil {
		seed = []byte(strconv.FormatInt(time.Now().UTC().UnixNano(), 10))
	}
	return &LocalProxyProbeProviderV1{
		control: control, instance: "core-local-proxy-probe:" + hostresources.Revision(seed)[:32],
	}
}

func (*LocalProxyProbeProviderV1) ProviderID() string { return "core-sing-box-local-proxy-probe-v1" }
func (p *LocalProxyProbeProviderV1) ProviderInstance() string {
	if p == nil {
		return ""
	}
	return p.instance
}

func (p *LocalProxyProbeProviderV1) Capability(ctx context.Context, target componenthealth.LocalProxyProbeTargetV1) componenthealth.LocalProxyProbeCapabilityV1 {
	value := componenthealth.LocalProxyProbeCapabilityV1{
		ProviderID: p.ProviderID(), ProviderInstance: p.ProviderInstance(), ResourceID: target.ResourceID,
		EndpointID: target.EndpointID, Protocol: target.Protocol,
	}
	if p == nil || p.control == nil || p.control.db == nil {
		value.ReasonCodes = []string{"CORE_LOCAL_PROXY_PROBE_UNAVAILABLE"}
		return componenthealth.FinalizeLocalProxyProbeCapabilityV1(value)
	}
	snapshot, err := p.snapshotForTarget(ctx, target)
	if err != nil || !containsLocalProxyProtocol(snapshot.LocalProxy.Protocols, target.Protocol) ||
		p.validateGuardLease(ctx, target) != nil {
		value.ReasonCodes = []string{"LOCAL_PROXY_PROBE_UNAVAILABLE"}
		return componenthealth.FinalizeLocalProxyProbeCapabilityV1(value)
	}
	value.Available = true
	return componenthealth.FinalizeLocalProxyProbeCapabilityV1(value)
}

func (p *LocalProxyProbeProviderV1) Probe(ctx context.Context, request componenthealth.LocalProxyProbeRequestV1) (componenthealth.LocalProxyProbeObservationV1, error) {
	capability := p.Capability(ctx, request.Target)
	if !capability.Available || capability.ProviderInstance != request.ProviderInstance {
		return componenthealth.LocalProxyProbeObservationV1{}, errors.New("local_proxy_probe_unavailable")
	}
	started := time.Now().UTC().UnixNano()
	if started < request.NotBeforeUnixNano {
		return componenthealth.LocalProxyProbeObservationV1{}, errors.New("local_proxy_probe_boundary_not_reached")
	}
	snapshot, err := p.snapshotForTarget(ctx, request.Target)
	if err != nil {
		return componenthealth.LocalProxyProbeObservationV1{}, err
	}
	var inbound model.Inbound
	if err := p.control.db.WithContext(ctx).Preload("Tls").First(&inbound, snapshot.InboundDatabaseID).Error; err != nil {
		return componenthealth.LocalProxyProbeObservationV1{}, errors.New("local_proxy_probe_configuration_unavailable")
	}
	content, err := p.control.hydratedInboundContent(ctx, &inbound)
	if err != nil {
		return componenthealth.LocalProxyProbeObservationV1{}, errors.New("local_proxy_probe_configuration_unavailable")
	}
	sinkRevision, err := localproxyprobe.RunTCP(ctx, localproxyprobe.TCPRequest{
		Bind: snapshot.Listener.Bind, Port: snapshot.Listener.Port, Protocol: request.Target.Protocol,
		HydratedInbound: content, ChallengeRevision: request.ChallengeRevision,
	})
	if err != nil {
		return componenthealth.LocalProxyProbeObservationV1{}, err
	}
	after, err := p.snapshotForTarget(ctx, request.Target)
	if err != nil || after.ConfigurationRevision != snapshot.ConfigurationRevision ||
		after.Effective.Revision != snapshot.Effective.Revision || p.validateGuardLease(ctx, request.Target) != nil {
		return componenthealth.LocalProxyProbeObservationV1{}, errors.New("local_proxy_probe_runtime_drift")
	}
	generation := p.nextGeneration(request.MinimumGeneration)
	probeID := hostresources.Revision(struct {
		Challenge, Protocol, Sink string
		Generation                uint64
		Started                   int64
	}{request.ChallengeRevision, string(request.Target.Protocol), sinkRevision, generation, started})
	completed := time.Now().UTC().UnixNano()
	target := request.Target
	value := componenthealth.LocalProxyProbeObservationV1{
		ProviderID: p.ProviderID(), ProviderInstance: p.ProviderInstance(), ResourceID: target.ResourceID,
		EndpointID: target.EndpointID, Protocol: target.Protocol, ConfigurationRevision: target.ConfigurationRevision,
		RuntimeRevision: target.RuntimeRevision, FactRevision: target.FactRevision,
		ListenerObservationRevision: target.ListenerObservationRevision, AuthenticationRevision: target.AuthenticationRevision,
		TLSRevision: target.TLSRevision, SystemProxyRevision: target.SystemProxyRevision,
		LeaseID: target.LeaseID, LeaseRevision: target.LeaseRevision, LeaseState: target.LeaseState,
		OperationID: target.OperationID, OperationRevision: target.OperationRevision,
		PlanRevision: target.PlanRevision, MarkerRevision: target.MarkerRevision,
		ChallengeRevision: request.ChallengeRevision, Generation: generation, ProbeID: probeID,
		StartedUnixNano: started, CompletedUnixNano: completed, ExpiresUnixNano: completed + int64(time.Minute),
		Passed: true, PositiveTransaction: true, MissingAuthenticationDenied: true,
		InvalidAuthenticationDenied: true, ExactTarget: true, ExactSink: true, SinkRevision: sinkRevision,
	}
	value.ResponderRevision = hostresources.Revision(struct{ Challenge, Probe, Sink string }{
		value.ChallengeRevision, value.ProbeID, value.SinkRevision,
	})
	return componenthealth.FinalizeLocalProxyProbeObservationV1(value), nil
}

func (p *LocalProxyProbeProviderV1) snapshotForTarget(ctx context.Context, target componenthealth.LocalProxyProbeTargetV1) (InboundFallbackSnapshotV1, error) {
	const prefix = "core:inbound:"
	if !strings.HasPrefix(target.ResourceID, prefix) {
		return InboundFallbackSnapshotV1{}, errors.New("local_proxy_probe_resource_invalid")
	}
	id64, err := strconv.ParseUint(strings.TrimPrefix(target.ResourceID, prefix), 10, 64)
	if err != nil || id64 == 0 {
		return InboundFallbackSnapshotV1{}, errors.New("local_proxy_probe_resource_invalid")
	}
	snapshot, err := p.control.Snapshot(ctx, uint(id64))
	if err != nil {
		return InboundFallbackSnapshotV1{}, err
	}
	if snapshot.ResourceID != target.ResourceID || snapshot.ConfigurationRevision != target.ConfigurationRevision ||
		snapshot.Effective.Revision != target.RuntimeRevision || !snapshot.LocalProxy.Candidate ||
		!snapshot.Effective.ConfigurationProven || !snapshot.Effective.Present {
		return InboundFallbackSnapshotV1{}, errors.New("local_proxy_probe_revision_drift")
	}
	return snapshot, nil
}

func (p *LocalProxyProbeProviderV1) validateGuardLease(ctx context.Context, target componenthealth.LocalProxyProbeTargetV1) error {
	var row model.InboundEndpointLease
	if err := p.control.db.WithContext(ctx).Where("lease_id = ?", target.LeaseID).First(&row).Error; err != nil {
		return err
	}
	if row.ProviderID != target.ProviderID || row.ResourceID != target.ResourceID || row.EndpointID != target.EndpointID ||
		row.LeaseRevision != target.LeaseRevision || row.State != string(target.LeaseState) ||
		row.ExpiresAtUnix <= time.Now().UTC().Unix() ||
		(row.State != string(hostresources.EndpointLeaseMutationPending) && row.State != string(hostresources.EndpointLeaseActive)) {
		return errors.New("local_proxy_probe_guard_lease_drift")
	}
	return nil
}

func (p *LocalProxyProbeProviderV1) nextGeneration(minimum uint64) uint64 {
	for {
		current := p.generation.Load()
		next := current + 1
		if next < minimum {
			next = minimum
		}
		if p.generation.CompareAndSwap(current, next) {
			return next
		}
	}
}

func containsLocalProxyProtocol(protocols []string, wanted hostresources.LocalProxyProtocolV1) bool {
	for _, protocol := range protocols {
		if protocol == string(wanted) {
			return true
		}
	}
	return false
}

var _ componenthealth.LocalProxyProbeProviderV1 = (*LocalProxyProbeProviderV1)(nil)
