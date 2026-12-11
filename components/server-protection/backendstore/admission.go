package backendstore

import (
	"context"

	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	componentstore "github.com/AviaryDevs/solovey-component-server-protection/service/backendstore"
	"github.com/AviaryDevs/solovey-component-server-protection/service/repository"
)

// Store adds Panel database admission to the component's typed store.
type Store struct{ *componentstore.Store }

func New(repository *repository.Repository) *Store {
	base := componentstore.New(repository)
	if base == nil {
		return nil
	}
	return &Store{Store: base}
}

// AdmitMaintenance spans only protection journal/reconciliation work. The
// existing Backend owns the lease, generation and nested context admission.
func (s *Store) AdmitMaintenance(ctx context.Context) (context.Context, func(), error) {
	return dbsqlite.AcquireOperation(ctx)
}
