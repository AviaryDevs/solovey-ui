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

type PlainUDPProbeProviderV1 struct {
	control    *Service
	instance   string
	generation atomic.Uint64
}

func NewPlainUDPProbeProviderV1(control *Service) *PlainUDPProbeProviderV1 {
	seed := make([]byte, 16)
	if _, err := rand.Read(seed); err != nil {
		seed = []byte(strconv.FormatInt(time.Now().UTC().UnixNano(), 10))
	}
	return &PlainUDPProbeProviderV1{control: control, instance: "core-udp-probe:" + hostresources.Revision(seed)[:32]}
}
func (*PlainUDPProbeProviderV1) ProviderID() string { return "core-sing-box-plain-udp-probe-v1" }
func (p *PlainUDPProbeProviderV1) ProviderInstance() string {
	if p == nil {
		return ""
	}
	return p.instance
}

func (p *PlainUDPProbeProviderV1) Capability(ctx context.Context, target componenthealth.ProtocolProbeTargetV1) componenthealth.ProtocolProbeCapabilityV1 {
	value := componenthealth.ProtocolProbeCapabilityV1{ProviderID: p.ProviderID(), ProviderInstance: p.ProviderInstance(), ResourceID: target.ResourceID, EndpointID: target.EndpointID, ProtocolClass: target.ProtocolClass}
	if p == nil || p.control == nil {
		value.ReasonCodes = []string{"CORE_PROBE_UNAVAILABLE"}
		return componenthealth.FinalizeProtocolProbeCapabilityV1(value)
	}
	snapshot, err := p.snapshotForTarget(ctx, target)
	if err != nil || !strings.EqualFold(snapshot.Type, "shadowsocks") || !snapshotHasUDP(snapshot) ||
		(target.ProtocolClass != hostresources.TransportPlainUDP && target.ProtocolClass != hostresources.TransportTCPUDPDual) {
		value.ReasonCodes = []string{"PROTOCOL_PROBE_UNAVAILABLE"}
		return componenthealth.FinalizeProtocolProbeCapabilityV1(value)
	}
	value.Available = true
	return componenthealth.FinalizeProtocolProbeCapabilityV1(value)
}

func (p *PlainUDPProbeProviderV1) Probe(ctx context.Context, request componenthealth.ProtocolProbeRequestV1) (componenthealth.ProtocolProbeObservationV1, error) {
	capability := p.Capability(ctx, request.Target)
	if !capability.Available || capability.ProviderInstance != request.ProviderInstance {
		return componenthealth.ProtocolProbeObservationV1{}, errors.New("plain_udp_probe_unavailable")
	}
	started := time.Now().UTC().UnixNano()
	if started < request.NotBeforeUnixNano {
		return componenthealth.ProtocolProbeObservationV1{}, errors.New("plain_udp_probe_boundary_not_reached")
	}
	snapshot, err := p.snapshotForTarget(ctx, request.Target)
	if err != nil {
		return componenthealth.ProtocolProbeObservationV1{}, err
	}
	var inbound model.Inbound
	if err = p.control.db.WithContext(ctx).First(&inbound, snapshot.InboundDatabaseID).Error; err != nil {
		return componenthealth.ProtocolProbeObservationV1{}, errors.New("plain_udp_probe_configuration_unavailable")
	}
	content, err := inbound.MarshalJSON()
	if err != nil {
		return componenthealth.ProtocolProbeObservationV1{}, errors.New("plain_udp_probe_configuration_unavailable")
	}
	if p.control.mutation.Hydrator == nil {
		return componenthealth.ProtocolProbeObservationV1{}, errors.New("plain_udp_probe_credentials_unavailable")
	}
	content, err = p.control.mutation.Hydrator.HydrateInbound(ctx, p.control.db.WithContext(ctx), &inbound, content)
	if err != nil {
		return componenthealth.ProtocolProbeObservationV1{}, errors.New("plain_udp_probe_credentials_unavailable")
	}
	err = localproxyprobe.RunShadowsocksUDP(ctx, localproxyprobe.UDPRequest{
		Bind: request.Target.ConfiguredBind, Port: request.Target.Port, AddressFamily: request.Target.AddressFamily,
		HydratedInbound: content, ChallengeRevision: request.ChallengeRevision,
	})
	if err != nil {
		return componenthealth.ProtocolProbeObservationV1{}, err
	}
	after, err := p.snapshotForTarget(ctx, request.Target)
	if err != nil || after.ConfigurationRevision != snapshot.ConfigurationRevision || after.Effective.Revision != snapshot.Effective.Revision {
		return componenthealth.ProtocolProbeObservationV1{}, errors.New("plain_udp_probe_runtime_drift")
	}
	generation := p.nextGeneration(request.MinimumGeneration)
	probeID := hostresources.Revision(struct {
		Challenge  string
		Generation uint64
		Started    int64
	}{request.ChallengeRevision, generation, started})
	completed := time.Now().UTC().UnixNano()
	value := componenthealth.ProtocolProbeObservationV1{ProviderID: p.ProviderID(), ProviderInstance: p.ProviderInstance(), ResourceID: request.Target.ResourceID, EndpointID: request.Target.EndpointID, ProtocolClass: request.Target.ProtocolClass,
		RuntimeRevision: request.Target.RuntimeRevision, CapabilityRevision: request.Target.CapabilityRevision, ConfigurationRevision: request.Target.ConfigurationRevision, SocketRevision: request.Target.SocketRevision,
		ContributionRevision: request.ContributionRevision, CompositionRevision: request.CompositionRevision, ManagedPlanRevision: request.ManagedPlanRevision, ChallengeRevision: request.ChallengeRevision,
		Generation: generation, ProbeID: probeID, StartedUnixNano: started, CompletedUnixNano: completed, ExpiresUnixNano: completed + int64(time.Minute), Passed: true, RequestResponse: true, ExactTarget: true,
		ResponderRevision: hostresources.Revision(struct{ Challenge, Probe string }{request.ChallengeRevision, probeID})}
	return componenthealth.FinalizeProtocolProbeObservationV1(value), nil
}

func (p *PlainUDPProbeProviderV1) nextGeneration(minimum uint64) uint64 {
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
func (p *PlainUDPProbeProviderV1) snapshotForTarget(ctx context.Context, target componenthealth.ProtocolProbeTargetV1) (InboundFallbackSnapshotV1, error) {
	prefix := "core:inbound:"
	if !strings.HasPrefix(target.ResourceID, prefix) {
		return InboundFallbackSnapshotV1{}, errors.New("plain_udp_probe_resource_invalid")
	}
	id64, err := strconv.ParseUint(strings.TrimPrefix(target.ResourceID, prefix), 10, 64)
	if err != nil || id64 == 0 {
		return InboundFallbackSnapshotV1{}, errors.New("plain_udp_probe_resource_invalid")
	}
	snapshot, err := p.control.Snapshot(ctx, uint(id64))
	if err != nil {
		return InboundFallbackSnapshotV1{}, err
	}
	if snapshot.ResourceID != target.ResourceID || snapshot.ConfigurationRevision != target.ConfigurationRevision || snapshot.Effective.Revision != target.RuntimeRevision ||
		snapshot.Listener.Port != target.Port || snapshot.Listener.Bind != target.ConfiguredBind || snapshot.Listener.AddressFamily != string(target.AddressFamily) {
		return InboundFallbackSnapshotV1{}, errors.New("plain_udp_probe_revision_drift")
	}
	return snapshot, nil
}
func snapshotHasUDP(value InboundFallbackSnapshotV1) bool {
	for _, network := range value.UDPTransport.EffectiveNetworks {
		if network == "udp" {
			return true
		}
	}
	return false
}
