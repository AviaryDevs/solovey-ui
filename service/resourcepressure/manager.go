package resourcepressure

import (
	"context"
	"time"

	"github.com/AviaryDevs/solovey-backend/storage/pressurejournal"
	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	domain "github.com/AviaryDevs/solovey-host/resourcepressure"
	"github.com/AviaryDevs/solovey-platform/pressureevidence"
	configstorage "github.com/AviaryDevs/solovey-ui/config/storage"
	panelpressure "github.com/AviaryDevs/solovey-ui/internal/ops/resourcepressure"
)

const PollInterval = 15 * time.Second

type Collector = domain.Collector
type Repository = pressurejournal.Repository
type SystemCollector = pressureevidence.SystemCollector

type Manager struct{ monitor *domain.Monitor }

var shared = newDefaultManager()

func Shared() *Manager { return shared }

func newDefaultManager() *Manager {
	thresholds := panelpressure.DefaultThresholds()
	evaluator, _ := domain.NewEvaluator(thresholds)
	return NewManager(evaluator, SystemCollector{
		Paths:      pressureevidence.Paths{DataPath: configstorage.GetDBFolderPath(), WALPath: configstorage.GetDBPath() + "-wal"},
		Thresholds: thresholds,
	}, Repository{DB: dbsqlite.DB})
}

func NewManager(evaluator *domain.Evaluator, collector Collector, repository Repository) *Manager {
	return newManager(evaluator, collector, repository, nil)
}

func newManager(evaluator *domain.Evaluator, collector Collector, repository Repository, now func() time.Time) *Manager {
	if evaluator == nil {
		evaluator, _ = domain.NewEvaluator(panelpressure.DefaultThresholds())
	}
	if collector == nil {
		collector = SystemCollector{}
	}
	return &Manager{monitor: domain.NewMonitor(evaluator, collector, domain.MonitorConfig{
		Acquire: dbsqlite.AcquireOperation, Persist: repository.Persist, Now: now, PollInterval: PollInterval,
	})}
}

func (m *Manager) hostMonitor() *domain.Monitor {
	if m == nil {
		return nil
	}
	return m.monitor
}

func (m *Manager) Start(ctx context.Context)         { m.hostMonitor().Start(ctx) }
func (m *Manager) Stop(ctx context.Context) error    { return m.hostMonitor().Stop(ctx) }
func (m *Manager) Observe(ctx context.Context) error { return m.hostMonitor().Observe(ctx) }
func (m *Manager) Current() domain.Snapshot          { return m.hostMonitor().Current() }

func (m *Manager) Admission(pressureClass string) panelpressure.Admission {
	return panelpressure.Decide(m.Current().State, pressureClass)
}
