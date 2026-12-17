//go:build linux && !minimal && !without_zapret && zapretproof

package privilegedbroker

import (
	"context"
	"errors"
	"github.com/AviaryDevs/solovey-platform/brokerframe"

	"github.com/AviaryDevs/solovey-component-zapret/binding/nftables"
	"github.com/AviaryDevs/solovey-runtime/network/planner"
)

// These records are local to the privileged owner, not framed broker verbs.
const (
	zapretPathCommit   Verb = "zapret.egress.commit"
	zapretPathRetire   Verb = "zapret.egress.retire"
	zapretPathResource      = "zapret-native-egress"
)

type zapretPathState string

const (
	zapretPathPrepared zapretPathState = "prepared"
	zapretPathMayLease zapretPathState = "may_have_leased"
)

type zapretPathRecord struct {
	nftables.ZapretPathCheckpoint
	State zapretPathState `json:"state,omitempty"`
}

func readZapretPath(row Response) (zapretPathRecord, bool) {
	var record zapretPathRecord
	valid := row.Receipt != nil && row.OK && brokerframe.DecodeStrict(row.Payload, &record) == nil && record.Generation == row.Receipt.RequestID &&
		validDigest(record.Generation) && validDigest(record.PlanRevision)
	return record, valid
}

// CommitZapretPath verifies the staged generation and retains its checkpoint
// in the existing file journal. peerRevision comes from the broker's attested
// Panel identity, never from an Outbound or framed request.
func (j *FileJournal) CommitZapretPath(ctx context.Context, path *nftables.ZapretNativePath, observe func(context.Context) (planner.Facts, error), peerRevision string) error {
	if j == nil || path == nil {
		return errZapretSocket
	}
	return path.Commit(ctx, observe, func(ctx context.Context, checkpoint nftables.ZapretPathCheckpoint) error {
		return j.recordZapretPath(ctx, checkpoint, peerRevision)
	}, func(ctx context.Context, checkpoint nftables.ZapretPathCheckpoint) error {
		return j.recordFirstZapretLease(ctx, checkpoint, peerRevision)
	})
}

func (j *FileJournal) recordZapretPath(ctx context.Context, checkpoint nftables.ZapretPathCheckpoint, peerRevision string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validDigest(peerRevision) || !validDigest(checkpoint.Generation) || !validDigest(checkpoint.PlanRevision) {
		return errZapretSocket
	}
	return j.withLocalRecords(zapretPathResource, func(records *localRecords) error {
		prior, retained, err := records.Retained(zapretPathCommit)
		if err != nil {
			return Failure(CodeRecoveryRequired, "previous Zapret egress generation requires guarded recovery")
		}
		if retained {
			// This broker's boot ID is read from procfs at native startup. A
			// different kernel boot destroys the old sockets, tables and BPF
			// links. A broker restart or Panel revision change does not.
			boot, err := currentBootID()
			old, valid := readZapretPath(prior)
			if err != nil || boot != j.bootID || !zapretKernelBootID.MatchString(boot) || !valid ||
				!zapretKernelBootID.MatchString(prior.Receipt.BrokerBootID) || old.Generation == checkpoint.Generation {
				return Failure(CodeRecoveryRequired, "previous Zapret egress generation requires guarded recovery")
			}
			if prior.Receipt.BrokerBootID == boot && (old.State != zapretPathPrepared || !checkpoint.ExcludesPriorRegistration(old.ZapretPathCheckpoint)) {
				return Failure(CodeRecoveryRequired, "previous Zapret egress generation requires guarded recovery")
			}
			// In the same boot, only a newly verified registration at the same
			// exclusive table and hook slots can replace a prepared generation.
		}
		return j.writeZapretPathRecordLocked(ctx, records, zapretPathRecord{checkpoint, zapretPathPrepared}, zapretPathCommit, "zapret-commit-", checkpoint.Generation, peerRevision,
			CompletionPolicy{RetainUntilRelease: true})
	})
}

// recordFirstZapretLease replaces the retained prepared record atomically.
// It is called under the live path lock, before the guard can pass packets.
func (j *FileJournal) recordFirstZapretLease(ctx context.Context, checkpoint nftables.ZapretPathCheckpoint, peerRevision string) error {
	return j.withLocalRecords(zapretPathResource, func(records *localRecords) error {
		retained, _, err := records.Retained(zapretPathCommit)
		record, valid := readZapretPath(retained)
		if err != nil || !valid || record.State != zapretPathPrepared || record.ZapretPathCheckpoint != checkpoint ||
			retained.Receipt.BrokerBootID != j.bootID || retained.Receipt.PeerRevision != peerRevision {
			return Failure(CodeRecoveryRequired, "first Zapret lease does not match the prepared generation")
		}
		record.State = zapretPathMayLease
		return j.writeZapretPathRecordLocked(ctx, records, record, zapretPathCommit, "zapret-lease-", checkpoint.Generation, peerRevision,
			CompletionPolicy{RetainUntilRelease: true})
	})
}

// RetireZapretUnleased releases a retained checkpoint only when its live
// owner can prove it never opened a lease and cleanly retired its resources.
func (j *FileJournal) RetireZapretUnleased(ctx context.Context, path *nftables.ZapretNativePath, peerRevision string) error {
	if j == nil || path == nil || !validDigest(peerRevision) {
		return errZapretSocket
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var retained Response
	err := j.withLocalRecords(zapretPathResource, func(records *localRecords) error {
		var err error
		retained, _, err = records.Retained(zapretPathCommit)
		return err
	})
	generation := path.Generation()
	record, valid := readZapretPath(retained)
	if err != nil || !valid || record.State != zapretPathPrepared || retained.Receipt.BrokerBootID != j.bootID ||
		retained.Receipt.PeerRevision != peerRevision || record.Generation != generation {
		return Failure(CodeRecoveryRequired, "live Zapret generation does not match the retained receipt")
	}
	if err := path.AbortUnleased(generation); err != nil {
		return errors.Join(Failure(CodeRecoveryRequired, "Zapret generation requires guarded recovery"), err)
	}
	return j.withLocalRecords(zapretPathResource, func(records *localRecords) error {
		if current, _, err := records.Retained(zapretPathCommit); err != nil || current.Receipt == nil || current.Receipt.ReceiptDigest != retained.Receipt.ReceiptDigest {
			return Failure(CodeRecoveryRequired, "retained Zapret egress generation changed during retirement")
		}
		retirement := struct{ Generation, CommitReceipt string }{generation, retained.Receipt.ReceiptDigest}
		return j.writeZapretPathRecordLocked(ctx, records, retirement, zapretPathRetire, "zapret-retire-", generation, peerRevision,
			CompletionPolicy{ReleasesVerb: zapretPathCommit})
	})
}

func (j *FileJournal) writeZapretPathRecordLocked(ctx context.Context, records *localRecords, value any, verb Verb, prefix, generation, peerRevision string, policy CompletionPolicy) error {
	return j.writeLocalZapretRecordLocked(ctx, records, zapretPathResource, value, verb, prefix, generation, peerRevision, policy)
}

func (j *FileJournal) checkZapretPath(grant ZapretSocketGrant) error {
	return j.withLocalRecords(zapretPathResource, func(records *localRecords) error {
		retained, _, err := records.Retained(zapretPathCommit)
		checkpoint, valid := readZapretPath(retained)
		if err != nil || !valid || checkpoint.State != zapretPathMayLease || retained.Receipt.BrokerBootID != j.bootID ||
			retained.Receipt.PeerRevision != grant.PeerRevision || checkpoint.Generation != grant.Generation ||
			checkpoint.PlanRevision != grant.Scope.PlanRevision() || checkpoint.SocketMark != grant.Scope.Mark() || checkpoint.Egress != grant.Scope.Egress() {
			return errZapretSocket
		}
		return nil
	})
}
