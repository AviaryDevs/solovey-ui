package privilegedbroker

import (
	"context"
	"errors"

	"github.com/AviaryDevs/solovey-platform/brokerstate"
)

func (s *Server) beginAuthority(parent context.Context) (*brokerstate.AuthorityLease[Attestor], error) {
	if s == nil || s.authority == nil {
		return nil, attestationFailure(PeerAttestationGenerationMismatch, errors.New("broker authority is not configured"))
	}
	lease, err := s.authority.Acquire(parent)
	if err != nil {
		return nil, attestationFailure(PeerAttestationGenerationMismatch, err)
	}
	return lease, nil
}

func (s *Server) RotateAuthority(ctx context.Context, next Attestor, revision string) error {
	if s == nil {
		return errors.New("broker authority generation is invalid")
	}
	return s.authority.Rotate(ctx, next, revision)
}

func (s *Server) AuthorityRevision() string {
	if s == nil {
		return ""
	}
	return s.authority.Revision()
}

func (a ManifestAttestor) AuthorityRevision() string { return a.Manifest.Revision }
