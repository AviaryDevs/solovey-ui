package tagrefs

import (
	"github.com/AviaryDevs/solovey-backend/storage/model"
	runtimerefs "github.com/AviaryDevs/solovey-runtime/config/tagrefs"
)

// ProjectionRows holds selected Panel rows fetched in the caller's transaction.
type ProjectionRows struct {
	Inbounds  []model.Inbound
	Outbounds []model.Outbound
	Endpoints []model.Endpoint
	Services  []model.Service
}

func (p ProjectionRows) Runtime() runtimerefs.ProjectionRows {
	return runtimerefs.ProjectionRows{
		Inbounds:  projectInbounds(p.Inbounds),
		Outbounds: projectOutbounds(p.Outbounds),
		Endpoints: projectEndpoints(p.Endpoints),
		Services:  projectServices(p.Services),
	}
}

func ValidateNativeOutboundGroups(rows []model.Outbound) error {
	return runtimerefs.ValidateNativeOutboundGroups(projectOutbounds(rows))
}

func ValidateTransportReferences(rows []model.Outbound, endpoints []model.Endpoint) error {
	return runtimerefs.ValidateTransportReferences(projectOutbounds(rows), projectEndpoints(endpoints))
}

func projectInbounds(rows []model.Inbound) []runtimerefs.Entity {
	if len(rows) == 0 {
		return nil
	}
	entities := make([]runtimerefs.Entity, len(rows))
	for i, row := range rows {
		entities[i] = runtimerefs.Entity{ID: row.Id, Type: row.Type, Tag: row.Tag, Options: row.Options}
	}
	return entities
}

func projectOutbounds(rows []model.Outbound) []runtimerefs.Entity {
	if len(rows) == 0 {
		return nil
	}
	entities := make([]runtimerefs.Entity, len(rows))
	for i, row := range rows {
		entities[i] = runtimerefs.Entity{ID: row.Id, Type: row.Type, Tag: row.Tag, Options: row.Options}
	}
	return entities
}

func projectEndpoints(rows []model.Endpoint) []runtimerefs.Entity {
	if len(rows) == 0 {
		return nil
	}
	entities := make([]runtimerefs.Entity, len(rows))
	for i, row := range rows {
		entities[i] = runtimerefs.Entity{ID: row.Id, Type: row.Type, Tag: row.Tag, Options: row.Options}
	}
	return entities
}

func projectServices(rows []model.Service) []runtimerefs.Entity {
	if len(rows) == 0 {
		return nil
	}
	entities := make([]runtimerefs.Entity, len(rows))
	for i, row := range rows {
		entities[i] = runtimerefs.Entity{ID: row.Id, Type: row.Type, Tag: row.Tag, Options: row.Options}
	}
	return entities
}
