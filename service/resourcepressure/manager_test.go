package resourcepressure

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	domain "github.com/AviaryDevs/solovey-host/resourcepressure"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type fixtureCollector struct {
	value float64
}

func (collector *fixtureCollector) Collect(_ context.Context, now time.Time) []domain.Signal {
	return []domain.Signal{{ID: "fixture.used_ratio", Status: domain.ProviderSupported, Value: collector.value, Unit: "ratio",
		ObservedAt: now.Unix(), ExpiresAt: now.Add(time.Minute).Unix()}}
}

func TestManagerPersistsOnlyTransitionsAndDistrustsRestoredPressure(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "pressure.db")),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.ResourcePressureState{}, &model.ResourcePressureTransition{}); err != nil {
		t.Fatal(err)
	}
	evaluator, err := domain.NewEvaluator([]domain.Threshold{{ID: "fixture.used_ratio", Direction: domain.HigherIsWorse,
		Warning: .8, Constrained: .9, Critical: .96, Required: true}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	collector := &fixtureCollector{value: .2}
	manager := newManager(evaluator, collector, Repository{DB: func() *gorm.DB { return db }}, func() time.Time { return now })
	if err := manager.Observe(context.Background()); err != nil {
		t.Fatal(err)
	}
	now = now.Add(domain.SampleInterval)
	if err := manager.Observe(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := manager.Current(); got.State != domain.StateNormal {
		t.Fatalf("two samples did not establish normal pressure: %#v", got)
	}
	now = now.Add(domain.SampleInterval)
	if err := manager.Observe(context.Background()); err != nil {
		t.Fatal(err)
	}
	var transitions int64
	if err := db.Model(&model.ResourcePressureTransition{}).Count(&transitions).Error; err != nil || transitions != 1 {
		t.Fatalf("transition persistence count=%d err=%v", transitions, err)
	}
	var rows int64
	if err := db.Model(&model.ResourcePressureState{}).Count(&rows).Error; err != nil || rows != 1 {
		t.Fatalf("bounded pressure aggregate rows=%d err=%v", rows, err)
	}

	restartedEvaluator, _ := domain.NewEvaluator([]domain.Threshold{{ID: "fixture.used_ratio", Direction: domain.HigherIsWorse,
		Warning: .8, Constrained: .9, Critical: .96, Required: true}})
	restarted := NewManager(restartedEvaluator, collector, Repository{DB: func() *gorm.DB { return db }})
	if got := restarted.Current(); got.State != domain.StateUnknown || got.ReasonCodes[0] != "pressure_not_observed" {
		t.Fatalf("restored durable pressure became current without fresh samples: %#v", got)
	}
}

func TestManagerPublishesSnapshotOnlyAfterDurableWrite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "pressure-retry.db")),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	evaluator, err := domain.NewEvaluator([]domain.Threshold{{ID: "fixture.used_ratio", Direction: domain.HigherIsWorse,
		Warning: .8, Constrained: .9, Critical: .96, Required: true}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	manager := newManager(evaluator, &fixtureCollector{value: .2}, Repository{DB: func() *gorm.DB { return db }}, func() time.Time { return now })

	if err := manager.Observe(context.Background()); err == nil {
		t.Fatal("Observe succeeded without durable pressure tables")
	}
	if got := manager.Current(); got.Revision != 0 || got.ReasonCodes[0] != "pressure_not_observed" {
		t.Fatalf("failed persistence published snapshot: %#v", got)
	}
	if err := db.AutoMigrate(&model.ResourcePressureState{}, &model.ResourcePressureTransition{}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(domain.SampleInterval)
	if err := manager.Observe(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := manager.Current(); got.Revision == 0 {
		t.Fatalf("successful retry did not publish snapshot: %#v", got)
	}
}

func TestSystemCollectorInventoryIsBoundedUniqueAndExplicit(t *testing.T) {
	now := time.Now().UTC()
	signals := (SystemCollector{}).Collect(context.Background(), now)
	if len(signals) == 0 || len(signals) > domain.MaxSignals {
		t.Fatalf("system signal inventory size=%d", len(signals))
	}
	seen := map[string]domain.Signal{}
	for _, signal := range signals {
		if _, duplicate := seen[signal.ID]; duplicate {
			t.Fatalf("system signal %q is duplicated", signal.ID)
		}
		if signal.Status == "" || signal.ObservedAt != now.Unix() || signal.ExpiresAt <= signal.ObservedAt {
			t.Fatalf("system signal lacks typed state/freshness: %#v", signal)
		}
		seen[signal.ID] = signal
	}
	for _, id := range []string{
		"filesystem.data.free_ratio", "filesystem.data.free_bytes", "filesystem.data.free_inode_ratio",
		"filesystem.temp.free_ratio", "filesystem.temp.free_bytes", "filesystem.temp.free_inode_ratio",
		"memory.used_ratio", "sqlite.wal.bytes", "sqlite.busy.rate", "process.goroutines",
		"process.fd.count", "process.fd.used_ratio", "cgroup.memory.used_ratio", "psi.memory.some_avg10",
		"http.active", "audit.queue.used_ratio", "operations.heavy.active",
	} {
		if _, ok := seen[id]; !ok {
			t.Errorf("system provider %q is absent", id)
		}
	}
}
