//go:build !minimal

package paidsubscriptions

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	paidsettings "github.com/AviaryDevs/solovey-component-paid-subscriptions/settings"
	"github.com/AviaryDevs/solovey-ui/componenthost"
	"github.com/AviaryDevs/solovey-ui/componenthost/lifecycle"
	dbsqlite "github.com/AviaryDevs/solovey-ui/database/sqlite"
	"github.com/AviaryDevs/solovey-ui/service"
	"github.com/robfig/cron/v3"
)

type paidTrackingScheduler struct {
	added   int
	removed int
}

func (s *paidTrackingScheduler) AddJob(string, cron.Job) (cron.EntryID, error) {
	s.added++
	return cron.EntryID(s.added), nil
}
func (*paidTrackingScheduler) Schedule(cron.Schedule, cron.Job) cron.EntryID { return 0 }
func (s *paidTrackingScheduler) RemoveJob(cron.EntryID)                      { s.removed++ }
func (s *paidTrackingScheduler) RemoveJobAndWait(context.Context, cron.EntryID) error {
	s.removed++
	return nil
}

func TestPaidComponentStartIsIdempotent(t *testing.T) {
	initPaidComponentTestDB(t)
	scheduler := &paidTrackingScheduler{}
	c := &component{}
	host := lifecycle.Context{Host: componenthost.Deps{
		Scheduler: scheduler,
		API: componenthost.APIDeps{
			Runtime: service.NewRuntimeWithCoreProvider(nil),
		},
	}}
	if err := c.Start(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	if scheduler.added != 1 {
		t.Fatalf("repeated Start added %d jobs", scheduler.added)
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if scheduler.removed != 1 {
		t.Fatalf("repeated Stop removed %d jobs", scheduler.removed)
	}
}

func TestPaidComponentStartFailsWithoutScheduler(t *testing.T) {
	initPaidComponentTestDB(t)
	c := &component{}
	if err := c.Start(context.Background(), lifecycle.Context{}); err == nil {
		t.Fatal("Start should fail when payment polling cannot be scheduled")
	}
	if c.started || c.unregisterSettingContribution != nil || c.unregisterTelegramActions != nil {
		t.Fatal("failed Start retained component runtime state")
	}
}

func TestPaidComponentStartFailsWithoutRuntime(t *testing.T) {
	initPaidComponentTestDB(t)
	c := &component{}
	host := lifecycle.Context{Host: componenthost.Deps{Scheduler: &paidTrackingScheduler{}}}
	if err := c.Start(context.Background(), host); err == nil {
		t.Fatal("Start should fail without the injected host runtime")
	}
	if c.started || c.unregisterSettingContribution != nil || c.unregisterTelegramActions != nil {
		t.Fatal("failed Start retained component runtime state")
	}
}

func TestPaidDropDataRemovesOwnedTablesAndSettings(t *testing.T) {
	initPaidComponentTestDB(t)
	c := &component{}
	if err := c.Migrate(context.Background(), lifecycle.Context{}); err != nil {
		t.Fatal(err)
	}
	if err := dbsqlite.DB().Create(&model.Setting{Key: paidsettings.EnabledKey, Value: "true"}).Error; err != nil {
		t.Fatal(err)
	}

	if err := c.DropData(context.Background(), lifecycle.Context{}); err != nil {
		t.Fatal(err)
	}
	for _, table := range componentManifest.Database.Tables {
		if dbsqlite.DB().Migrator().HasTable(table) {
			t.Fatalf("paid DropData left table %s", table)
		}
	}
	var settingsCount int64
	if err := dbsqlite.DB().Model(&model.Setting{}).Where("key IN ?", paidsettings.AllKeys()).Count(&settingsCount).Error; err != nil {
		t.Fatal(err)
	}
	if settingsCount != 0 {
		t.Fatalf("paid DropData left %d setting rows", settingsCount)
	}
}

func initPaidComponentTestDB(t *testing.T) {
	t.Helper()
	tempDir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", tempDir)
	if err := dbsqlite.Init(filepath.Join(tempDir, "s-ui.db")); err != nil {
		if strings.Contains(err.Error(), "go-sqlite3 requires cgo") {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	testDB := dbsqlite.DB()
	t.Cleanup(func() {
		if testDB != nil {
			if sqlDB, err := testDB.DB(); err == nil {
				_ = sqlDB.Close()
				time.Sleep(25 * time.Millisecond)
			}
		}
	})
}
