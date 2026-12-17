//go:build linux && !minimal

package privilegedbroker

import (
	"time"

	"github.com/AviaryDevs/solovey-platform/brokerstate"
)

type localRecords = brokerstate.LocalRecords

func (j *FileJournal) withLocalRecords(resource string, use func(*localRecords) error) error {
	return j.store.WithLocalRecords(resource, use)
}

func (j *FileJournal) completeLocal(records *localRecords, request Request, peerRevision string, response Response, policy CompletionPolicy, now time.Time) error {
	commit := func() error {
		return records.Complete(brokerstate.Request(request), peerRevision, response, policy, now)
	}
	if j.localCommit != nil {
		return j.localCommit(commit)
	}
	return commit()
}
