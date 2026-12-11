//go:build !minimal

package blockcheck

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	feature "github.com/AviaryDevs/solovey-component-blockcheck"
	"github.com/AviaryDevs/solovey-component-blockcheck/panelstore"
	"github.com/AviaryDevs/solovey-ui/componenthost"
	"github.com/AviaryDevs/solovey-ui/componenthost/installstate"
	"github.com/AviaryDevs/solovey-ui/componenthost/supervisor"
	configstorage "github.com/AviaryDevs/solovey-ui/config/storage"
	dbbackup "github.com/AviaryDevs/solovey-ui/database/backup"
	dbsqlite "github.com/AviaryDevs/solovey-ui/database/sqlite"
	"github.com/AviaryDevs/solovey-ui/internal/components/manifest"
	"github.com/AviaryDevs/solovey-ui/service"
)

func openBlockCheckArchiveDB(t *testing.T) {
	t.Helper()
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	installed := filepath.Join(t.TempDir(), "installed.json")
	t.Setenv(installstate.InstalledFileEnv, installed)
	if _, err := installstate.SetInstalled(installed, []manifest.Manifest{feature.Manifest()}, feature.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := dbsqlite.Init(configstorage.GetDBPath()); err != nil {
		if strings.Contains(err.Error(), "go-sqlite3 requires cgo") {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dbsqlite.Close() })
	if _, err := (&service.SettingService{}).GetAllSetting(); err != nil {
		t.Fatal(err)
	}
}

func TestBlockCheckRestoresPreMigrationArchive(t *testing.T) {
	openBlockCheckArchiveDB(t)
	file, err := os.Open("testdata/catalog-v1.sqlite.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	zipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer zipped.Close()
	archive, err := io.ReadAll(zipped)
	if err != nil {
		t.Fatal(err)
	}
	dbbackup.SetSendSighupHook(func() error { return nil })
	t.Cleanup(func() { dbbackup.SetSendSighupHook(nil) })
	if err := dbbackup.Restore(backupMultipartFile{Reader: bytes.NewReader(archive)}); err != nil {
		t.Fatal(err)
	}
	db := dbsqlite.DB()
	catalog, err := storage.ReadCatalog(t.Context(), db)
	if err != nil || catalog.Revision() != "77c5e47866995be02fbdc6f0c52e130be5f182d8735f275aaf74c7df4cf1eebe" {
		t.Fatalf("restore changed the v1 catalog revision: %v", err)
	}
	if _, present := catalog.Group("youtube"); present {
		t.Fatal("restore resurrected the deleted default group")
	}
	if _, present, err := (panelSettings{}).Read(db, feature.CatalogSettingKey); err != nil || present {
		t.Fatalf("archive was not normalized to v2: %v", err)
	}
}

func TestBlockCheckBackupRestorePreservesCatalogRevisionAndUserEdits(t *testing.T) {
	openBlockCheckArchiveDB(t)
	ctx := t.Context()
	if err := supervisor.New(componenthost.Deps{}).Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	catalog, err := storage.ReadCatalog(ctx, dbsqlite.DB())
	if err != nil {
		t.Fatal(err)
	}
	edited, err := storage.ChangeCatalog(ctx, dbsqlite.DB(), feature.CatalogChange{Action: "delete", ID: "youtube", ExpectedRevision: catalog.Revision()})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		transfer := largeCatalogGroup(i).Export()
		edited, err = storage.ChangeCatalog(ctx, dbsqlite.DB(), feature.CatalogChange{Action: "import", Transfer: &transfer, ExpectedRevision: edited.Revision()})
		if err != nil {
			t.Fatal(err)
		}
	}
	if payload, err := json.Marshal(edited); err != nil || len(payload) <= feature.MaxCatalogBytes {
		t.Fatalf("fixture does not exceed the legacy %d byte limit: %d %v", feature.MaxCatalogBytes, len(payload), err)
	}
	now := time.Now().UTC()
	if err := storage.RetainHistory(ctx, dbsqlite.DB(), feature.HistoryRun{ID: "archive-run", StartedAt: now.Add(-time.Second), FinishedAt: now, Phase: "CANCELED",
		GroupIDs: []string{"voice"}, Groups: []feature.HistoryGroup{largeHistoryGroup("voice", 1024)}}); err != nil {
		t.Fatal(err)
	}
	archive, err := dbbackup.Export("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storage.ChangeCatalog(ctx, dbsqlite.DB(), feature.CatalogChange{Action: "delete", ID: edited.Groups[len(edited.Groups)-1].ID, ExpectedRevision: edited.Revision()}); err != nil {
		t.Fatal(err)
	}
	dbbackup.SetSendSighupHook(func() error { return nil })
	t.Cleanup(func() { dbbackup.SetSendSighupHook(nil) })
	if err := dbbackup.Restore(backupMultipartFile{Reader: bytes.NewReader(archive)}); err != nil {
		t.Fatal(err)
	}
	restored, err := storage.ReadCatalog(ctx, dbsqlite.DB())
	if err != nil || restored.Revision() != edited.Revision() {
		t.Fatalf("catalog revision did not survive restore: %v", err)
	}
	if _, exists := restored.Group("youtube"); exists {
		t.Fatal("restore resurrected a deleted default group")
	}
	history, err := storage.ReadHistoryPage(ctx, dbsqlite.DB(), now, panelstore.HistoryFilter{GroupID: "voice"})
	if err != nil || len(history.Runs) != 1 || history.Runs[0].ID != "archive-run" || history.Runs[0].Phase != "CANCELED" ||
		len(history.Runs[0].Groups) != 1 || len(history.Runs[0].Groups[0].Report.Results) != 1 {
		t.Fatalf("backup restore lost scoped history: %+v %v", history, err)
	}
	row := history.Runs[0].Groups[0].Report.Results[0]
	if row.AttemptedAddress != "" || row.Socket == nil || row.Socket.Interface != "" || row.Socket.Egress != "fixture" {
		t.Fatal("backup restore lost redaction or comparison evidence")
	}
}

type backupMultipartFile struct{ *bytes.Reader }

func (backupMultipartFile) Close() error { return nil }

func largeCatalogGroup(index int) feature.Group {
	group := feature.Group{Name: fmt.Sprintf("Imported service %02d", index), Disabled: true}
	for i := range 100 {
		group.Targets = append(group.Targets, feature.Target{
			Name: fmt.Sprintf("Public test endpoint %03d", i), Host: fmt.Sprintf("endpoint-%03d.example", i),
			Role: strings.Repeat("r", 96), Probes: []feature.Probe{feature.TCP},
		})
	}
	return group
}

func largeHistoryGroup(id string, size int) feature.HistoryGroup {
	return feature.HistoryGroup{Report: feature.Report{GroupID: id, Results: []feature.Result{
		{Status: feature.OK, Reason: strings.Repeat("x", size), AttemptedAddress: "9.9.9.9", Socket: &feature.SocketEvidence{Egress: "fixture", Interface: "secret-if"}},
	}}}
}
