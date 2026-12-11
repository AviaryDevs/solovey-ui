package service

import (
	"github.com/AviaryDevs/solovey-runtime/core/entityapply"
	"gorm.io/gorm"
)

type configServiceCoreObjectApplier struct {
	service *ConfigService
	db      *gorm.DB
}

func (s *ConfigService) configCoreObjectApplier(db *gorm.DB) entityapply.ObjectApplier {
	if s.coreObjectApplier != nil {
		return s.coreObjectApplier
	}
	return configServiceCoreObjectApplier{service: s, db: db}
}

func (a configServiceCoreObjectApplier) RemoveOutbounds(tags []string) error {
	return a.service.OutboundService.RemoveOutboundsFromCore(tags)
}

func (a configServiceCoreObjectApplier) RemoveEndpoints(tags []string) error {
	return a.service.EndpointService.RemoveEndpointsFromCore(tags)
}

func (a configServiceCoreObjectApplier) RemoveInbounds(tags []string) error {
	return a.service.InboundService.RemoveInboundsFromCore(tags)
}

func (a configServiceCoreObjectApplier) RemoveServices(tags []string) error {
	return a.service.ServicesService.RemoveServicesFromCore(tags)
}

func (a configServiceCoreObjectApplier) RestartOutbounds(ids []uint) error {
	return a.service.OutboundService.RestartOutbounds(a.db, ids)
}

func (a configServiceCoreObjectApplier) RestartEndpoints(ids []uint) error {
	return a.service.EndpointService.RestartEndpoints(a.db, ids)
}

func (a configServiceCoreObjectApplier) RestartInbounds(ids []uint) error {
	return a.service.InboundService.RestartInbounds(a.db, ids)
}

func (a configServiceCoreObjectApplier) RestartServices(ids []uint) error {
	return a.service.ServicesService.RestartServices(a.db, ids)
}
