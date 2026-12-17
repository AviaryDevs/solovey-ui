package health

import (
	"context"
	"time"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/health"
)

type ProofKind = canonical.ProofKind
type Evidence = canonical.Evidence
type Requirement = canonical.Requirement

const (
	ConfigValid       = canonical.ConfigValid
	Applied           = canonical.Applied
	RuntimeReady      = canonical.RuntimeReady
	ProbeOK           = canonical.ProbeOK
	DataPlaneVerified = canonical.DataPlaneVerified
	EndToEndVerified  = canonical.EndToEndVerified
)

func Revision(value string) string { return canonical.Revision(value) }
func WithEvidence(result Result, owner string, proof ProofKind, source, observedRevision string, now time.Time, maxAge time.Duration) Result {
	return canonical.WithEvidence(result, owner, proof, source, observedRevision, now, maxAge)
}
func Require(ctx context.Context, resourceID string, requirement Requirement) Result {
	return canonical.Require(ctx, resourceID, requirement)
}
