//go:build !minimal

package blockcheck

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AviaryDevs/solovey-backend/storage/durableowner"
	"github.com/AviaryDevs/solovey-backend/storage/model"
	feature "github.com/AviaryDevs/solovey-component-blockcheck"
	"github.com/AviaryDevs/solovey-ui/componenthost"
	"github.com/gin-gonic/gin"
	sqlite3 "github.com/mattn/go-sqlite3"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openCatalogTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "blockcheck.db")+"?_journal_mode=WAL&_busy_timeout=5000"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.Setting{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestBlockCheckSettingsReserveWriterOnBackendTransaction(t *testing.T) {
	db := openCatalogTestDB(t)
	ctx := t.Context()
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	competitor, err := pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer competitor.Close()
	if _, err := competitor.ExecContext(ctx, "PRAGMA busy_timeout=0"); err != nil {
		t.Fatal(err)
	}
	const probe = "UPDATE settings SET value = value WHERE 0"
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := (panelSettings{}).ReserveWrite(tx); err != nil {
			return err
		}
		_, err := competitor.ExecContext(ctx, probe)
		var driver sqlite3.Error
		if !errors.As(err, &driver) || driver.Code != sqlite3.ErrBusy {
			t.Fatalf("another connection could write before the catalog read: %v", err)
		}
		return feature.ErrStaleCatalog
	})
	if !errors.Is(err, feature.ErrStaleCatalog) {
		t.Fatalf("stale revision was not preserved: %v", err)
	}
	if _, err := competitor.ExecContext(ctx, probe); err != nil {
		t.Fatalf("writer was not released after rollback: %v", err)
	}
}

func TestBlockCheckRegistersDurableCatalogAndHistory(t *testing.T) {
	manifest, registered := durableowner.Lookup(feature.ID)
	if !registered || !slices.Equal(manifest.Database.Tables, []string{feature.CatalogGroupTable, feature.HistoryGroupTable, feature.HistoryRunTable}) ||
		!slices.Equal(manifest.Database.Settings, []string{feature.CatalogRevisionSettingKey, feature.CatalogSettingKey, feature.HistorySettingKey}) ||
		manifest.Database.SchemaVersion != "3" || manifest.Database.MigrationVersion != "3" ||
		manifest.Database.CompatibilityRange.MinimumSchema != "1" || manifest.Database.CompatibilityRange.MaximumSchema != "3" ||
		manifest.DefaultEnabled {
		t.Fatalf("incorrect ComponentHost registration: %+v", manifest)
	}
}

func TestBlockCheckAuthorizationAndBoundsPrecedeExecution(t *testing.T) {
	for _, spec := range []struct {
		method, path, scope string
		limit               int
	}{
		{"GET", "/groups", "blockcheck.groups.read", 0}, {"POST", "/groups", "blockcheck.groups.write", feature.MaxGroupChangeBytes},
		{"GET", "/options", "blockcheck.options.read", 0}, {"GET", "/history", "blockcheck.history.read", 0}, {"POST", "/run", "blockcheck.run", 8 << 10},
		{"POST", "/run/stream", "blockcheck.run", feature.MaxSuiteRequestBytes}, {"POST", "/run/cancel", "blockcheck.run", 512},
	} {
		t.Run(spec.method+spec.path, func(t *testing.T) {
			g := gin.New()
			allow := false
			registerRoutes(g.Group("/api"), componenthost.Ports{Auth: componenthost.AuthDeps{RequireScope: func(c *gin.Context, scope string, roles ...string) bool {
				if scope != spec.scope || !slices.Equal(roles, []string{"admin"}) {
					t.Fatalf("unbound authorization: %q %v", scope, roles)
				}
				if !allow {
					c.AbortWithStatus(http.StatusForbidden)
				}
				return allow
			}}, HTTP: componenthost.HTTPDeps{JSONObj: func(c *gin.Context, _ any, err error) {
				if err == nil {
					t.Fatal("invalid request could reach execution")
				}
				c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
			}}}, nil, localProvider{})
			req := func(body string) int {
				w := httptest.NewRecorder()
				g.ServeHTTP(w, httptest.NewRequest(spec.method, "/api/components/blockcheck"+spec.path, strings.NewReader(body)))
				return w.Code
			}
			if status := req(`{"unexpected":true}`); status != http.StatusForbidden {
				t.Fatalf("unauthorized request status %d", status)
			}
			if spec.method == http.MethodPost {
				allow = true
				for _, body := range []string{`{"unexpected":true}`, strings.Repeat(" ", spec.limit) + `{}`, `{} {}`} {
					if status := req(body); status != http.StatusBadRequest {
						t.Fatalf("invalid request status %d", status)
					}
				}
			}
		})
	}
}
