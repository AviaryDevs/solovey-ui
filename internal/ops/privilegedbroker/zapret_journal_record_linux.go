//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"regexp"
	"time"

	"github.com/AviaryDevs/solovey-platform/brokerstate"
)

var zapretKernelBootID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Use one complete row per transition so an interrupted write does not
// leave an active mutation that blocks unrelated broker operations.
func (j *FileJournal) writeLocalZapretRecordLocked(ctx context.Context, records *localRecords, resource string, value any, verb Verb, prefix, generation, peerRevision string, policy CompletionPolicy) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	status := records.Status()
	sequence := status.FenceSequence + 1
	if sequence == 0 || status.Sequence+1 == 0 || status.Unresolved {
		return Failure(CodeRecoveryRequired, "broker journal has unresolved or exhausted mutation authority")
	}
	idempotency := prefix + generation
	if records.Seen(idempotency) {
		return Failure(CodeRecoveryRequired, "cannot reuse a Zapret lifecycle receipt")
	}
	payload, digest, err := MarshalPayload(value)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	request := Request{ProtocolVersion: ProtocolVersion, CapabilityRevision: CapabilityRevision, BootID: j.bootID,
		Role: RolePanel, Verb: verb, RequestID: generation, OperationID: resource,
		IdempotencyKey: idempotency, Fence: Fence{Resource: resource, Sequence: sequence, Token: generation},
		DeadlineAt: now.Add(30 * time.Second).UnixMilli(), Payload: payload, PayloadDigest: digest}
	response := brokerstate.SuccessResponse(brokerstate.Request(request), CapabilityRevision)
	response.Payload, response.PayloadDigest = payload, digest
	return j.completeLocal(records, request, peerRevision, response, policy, now)
}
