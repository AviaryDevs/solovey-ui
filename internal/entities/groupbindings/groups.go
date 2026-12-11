// Package groupbindings projects Panel rows into the shared group owner.
package groupbindings

import (
	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-runtime/config/groupcomposition"
)

func BuildInbounds(rows []model.Inbound) (groupcomposition.InboundIndex, error) {
	entities := make([]groupcomposition.Entity, len(rows))
	for i, row := range rows {
		entities[i] = groupcomposition.Entity{Type: row.Type, Tag: row.Tag, Options: row.Options}
	}
	return groupcomposition.BuildInbounds(entities)
}

func BuildOutbounds(rows []model.Outbound) (groupcomposition.OutboundIndex, error) {
	entities := make([]groupcomposition.Entity, len(rows))
	for i, row := range rows {
		entities[i] = groupcomposition.Entity{Type: row.Type, Tag: row.Tag, Options: row.Options}
	}
	return groupcomposition.BuildOutbounds(entities)
}
