//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"fmt"
	"time"

	"github.com/AviaryDevs/solovey-platform/brokerstate"
	"github.com/AviaryDevs/solovey-runtime/network/planner"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
)

const zapretSystemdResource = "zapret-systemd-mark"

// previewZapretMarkBatch observes the next serials without claiming them.
func (j *FileJournal) previewZapretMarkBatch(peer PeerIdentity, bindings int) (uint32, error) {
	var next uint32
	err := j.withLocalRecords(zapretSystemdResource, func(records *localRecords) error {
		var err error
		next, err = previewZapretMarkRange(records.Status(), j.bootID, peer, bindings)
		return err
	})
	return next, err
}

func previewZapretMarkRange(status brokerstate.LocalStatus, bootID string, peer PeerIdentity, bindings int) (uint32, error) {
	used := status.FenceSequence
	if status.Unresolved || peer.BootID != bootID || !validDigest(peer.Revision) || used > uint64(planner.ZapretMaxSerial) {
		return 0, Failure(CodeRecoveryRequired, "Zapret mark reservation requires journal recovery")
	}
	available := uint64(planner.ZapretMaxSerial) - used
	if uint64(bindings) > available || uint64(bindings) > ^uint64(0)-status.Sequence {
		return 0, fmt.Errorf("%w: %d requested, %d mark serials remain for this boot", errZapretMarkBudget, bindings, available)
	}
	return uint32(used + 1), nil
}

// reserveZapretMark consumes a serial before any socket can receive it. A
// failed or interrupted activation still cannot reuse the old serial. Use a
// completed journal row: there is nothing to replay after a broker restart.
func (j *FileJournal) reserveZapretMark(ctx context.Context, peer PeerIdentity, target zapretactivation.Request, generation string) (uint32, error) {
	var next uint32
	err := j.withLocalRecords(zapretSystemdResource, func(records *localRecords) error {
		status := records.Status()
		if err := ctx.Err(); err != nil {
			return err
		}
		sequence := status.FenceSequence + 1
		if sequence == 0 || sequence > uint64(planner.ZapretMaxSerial) || status.Sequence+1 == 0 || status.Unresolved ||
			peer.BootID != j.bootID || !validDigest(peer.Revision) || !validDigest(generation) {
			return Failure(CodeRecoveryRequired, "Zapret mark reservation requires journal recovery")
		}
		payload, digest, err := MarshalPayload(target)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		request := Request{ProtocolVersion: ProtocolVersion, CapabilityRevision: CapabilityRevision, BootID: j.bootID,
			Role: RolePanel, Verb: "zapret.path.reserve", RequestID: generation, OperationID: zapretSystemdResource,
			IdempotencyKey: "zapret-reserve-" + generation, Fence: Fence{Resource: zapretSystemdResource, Sequence: sequence, Token: generation},
			DeadlineAt: now.Add(15 * time.Second).UnixMilli(), Payload: payload, PayloadDigest: digest}
		response := brokerstate.SuccessResponse(brokerstate.Request(request), CapabilityRevision)
		if err := j.completeLocal(records, request, peer.Revision, response, CompletionPolicy{}, now); err != nil {
			return err
		}
		next = uint32(sequence)
		return nil
	})
	return next, err
}
