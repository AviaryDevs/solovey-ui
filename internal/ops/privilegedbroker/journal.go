package privilegedbroker

import (
	"errors"
	"runtime"
	"time"

	"github.com/AviaryDevs/solovey-platform/brokerstate"
)

type CompletionPolicy = brokerstate.CompletionPolicy

type Journal interface {
	Begin(Request, PeerIdentity, string, time.Time) (*Response, *Receipt, error)
	Commit(Request, *Receipt, Response, CompletionPolicy, time.Time) (Response, error)
	Unresolved() []Receipt
}

// CompletedMutationAuthority exposes only an already committed typed broker
// result for the broker's recovery handlers.
type CompletedMutationAuthority interface {
	CompletedMutation(operationID string, verb Verb, fenceResource string) (Response, error)
}

type FileJournal struct {
	store       *brokerstate.FileJournal
	bootID      string
	localCommit func(func() error) error // test seam for the result at the storage boundary
}

func journalLayout(root, bootID string, verify func(string) error) brokerstate.Layout {
	return brokerstate.Layout{Root: root, DirectoryName: "solovey-ui-broker", BootID: bootID,
		LegacyRetainedVerb: VerbSSHStage, VerifyOwner: verify}
}

func OpenFileJournal(root, bootID string) (*FileJournal, error) {
	if runtime.GOOS == "windows" {
		return nil, errors.New("broker journal root ownership mode is unsafe")
	}
	return openFileJournal(journalLayout(root, bootID, validateOwnedByRoot))
}

func openFileJournal(layout brokerstate.Layout) (*FileJournal, error) {
	state, err := brokerstate.Open(layout)
	if err != nil {
		return nil, err
	}
	return &FileJournal{store: state, bootID: layout.BootID}, nil
}

func (j *FileJournal) Begin(request Request, peer PeerIdentity, digest string, now time.Time) (*Response, *Receipt, error) {
	return j.store.Begin(brokerstate.Request(request), peer.Revision, digest, now)
}

func (j *FileJournal) Commit(request Request, receipt *Receipt, response Response, policy CompletionPolicy, now time.Time) (Response, error) {
	return j.store.Commit(brokerstate.Request(request), receipt, response, policy, now)
}

func (j *FileJournal) Unresolved() []Receipt { return j.store.Unresolved() }

func (j *FileJournal) CompletedMutation(operationID string, verb Verb, fenceResource string) (Response, error) {
	return j.store.CompletedMutation(operationID, verb, fenceResource)
}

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
