//go:build !minimal

package importxui

import (
	"context"
	"github.com/AviaryDevs/solovey-component-import-xui/application"
	"time"

	"github.com/AviaryDevs/solovey-component-import-xui/preview"
	"github.com/AviaryDevs/solovey-component-import-xui/source"
	"github.com/AviaryDevs/solovey-ui/service"

	"gorm.io/gorm"
)

func planHistorical(ctx context.Context, src *source.Database, plan *MigrationPlan) error {
	return preview.AddHistorical(ctx, src, plan)
}

func (s *applyState) applyHistorical(ctx context.Context, tx *gorm.DB, src *source.Database, opts ApplyOptions) error {
	if !s.hasKind(KindHistory) {
		return nil
	}
	item := s.item(KindHistory, "traffic")
	if item.Action == ActionSkip {
		return nil
	}
	if err := checkContext(ctx); err != nil {
		return err
	}
	now := time.Now().Unix()
	if opts.Now != nil {
		now = opts.Now()
	}
	stats, err := application.HistoricalObservations(src, now)
	if err != nil {
		return err
	}
	if err := (&service.StatsService{}).ImportHistoricalObservations(tx, stats); err != nil {
		return err
	}
	s.report.Summary.Historical.Total = len(stats)
	s.report.Summary.Historical.Imported = len(stats)
	s.report.warn("historical_aggregated_only")
	s.progress("historical", "stats")
	return nil
}
