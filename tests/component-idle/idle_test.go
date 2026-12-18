//go:build component_idle_proof

package componentidle_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-backend/settings/store"
	hostlifecycle "github.com/AviaryDevs/solovey-host/componenthost"
	// Load the generated profile through the same entry package as main.go.
	_ "github.com/AviaryDevs/solovey-ui/app"
	"github.com/AviaryDevs/solovey-ui/componenthost"
	"github.com/AviaryDevs/solovey-ui/componenthost/enabledstate"
	"github.com/AviaryDevs/solovey-ui/componenthost/fallbacktargets"
	"github.com/AviaryDevs/solovey-ui/componenthost/installstate"
	"github.com/AviaryDevs/solovey-ui/componenthost/registry"
	"github.com/AviaryDevs/solovey-ui/componenthost/resources"
	"github.com/AviaryDevs/solovey-ui/componenthost/state"
	"github.com/AviaryDevs/solovey-ui/componenthost/supervisor"
	configstorage "github.com/AviaryDevs/solovey-ui/config/storage"
	dbsqlite "github.com/AviaryDevs/solovey-ui/database/sqlite"
)

func TestGeneratedCompositionRemainsIdle(t *testing.T) {
	profile := os.Getenv("SOLOVEY_TEST_COMPONENT_PROFILE")
	var expected []string
	switch profile {
	case "full":
		expected = []string{"blockcheck", "fallback-html", "import-xui", "observability-extra", "paid-subscriptions", "remote-outbound-subscriptions", "server-protection", "telegram", "zapret"}
	case "core":
	default:
		t.Fatalf("unsupported component proof profile %q", profile)
	}
	owners := registry.Components()
	var actual []string
	for _, owner := range owners {
		actual = append(actual, owner.Manifest.ID)
	}
	slices.Sort(actual)
	if !slices.Equal(actual, expected) {
		t.Fatalf("%s linked components %v, want %v", profile, actual, expected)
	}

	dir := t.TempDir()
	installedPath := filepath.Join(dir, "installed.json")
	t.Setenv("SUI_DB_FOLDER", dir)
	t.Setenv(installstate.InstalledFileEnv, installedPath)
	if err := dbsqlite.Init(configstorage.GetDBPath()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := dbsqlite.Close(); err != nil {
			t.Error(err)
		}
	})
	s := supervisor.New(componenthost.Deps{})
	ctx := t.Context()
	t.Cleanup(func() {
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.Stop(stop); err != nil {
			t.Error(err)
		}
	})

	metadata := installstate.Metadata{Version: installstate.InstalledMetadataVersion, Profile: profile, Binary: profile}
	// A saved enabled setting cannot activate a component before installation.
	for _, owner := range owners {
		if err := store.UpsertValue(dbsqlite.DB(), enabledstate.SettingKey(owner.Manifest.ID), "true"); err != nil {
			t.Fatal(err)
		}
	}
	if err := installstate.Store(installedPath, metadata); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	assertIdle(t, s, expected)
	if installed, err := state.Components(); err != nil || len(installed) != 0 {
		t.Fatalf("uninstalled owner is reported as installed: %+v (%v)", installed, err)
	}
	if profile == "core" {
		return
	}

	for _, owner := range owners {
		metadata.Components = append(metadata.Components, installstate.InstalledComponent{
			ID: owner.Manifest.ID, Delivery: owner.Manifest.Delivery, Installed: true,
		})
		if err := store.UpsertValue(dbsqlite.DB(), enabledstate.SettingKey(owner.Manifest.ID), "false"); err != nil {
			t.Fatal(err)
		}
	}
	if err := installstate.Store(installedPath, metadata); err != nil {
		t.Fatal(err)
	}
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	assertIdle(t, s, expected)
	installed, err := state.Components()
	if err != nil || len(installed) != len(expected) {
		t.Fatalf("installed inventory %v (%v), want %d owners", installed, err, len(expected))
	}
	for _, owner := range installed {
		if !owner.AvailableInBinary || !owner.Installed || owner.Enabled || owner.Active || owner.ObservedLifecycle.Phase != hostlifecycle.LifecycleNotObserved {
			t.Errorf("disabled owner admitted or called: %+v", owner)
		}
	}
}

func assertIdle(t *testing.T, s *supervisor.Supervisor, ids []string) {
	t.Helper()
	active, err := state.ActiveIDs()
	if err != nil || len(active) != 0 {
		t.Fatalf("inactive composition exposed active owners %v (%v)", active, err)
	}
	if routes := registry.APIRouteRegistrarsByComponentIDs(active); len(routes) != 0 {
		t.Errorf("inactive composition exposed %d route registrars", len(routes))
	}
	for _, id := range ids {
		// Read the last supervisor call independently of install-state projection.
		if observation := state.LifecycleForComponent(id, true, true); s.ComponentStarted(id) || observation.ObservedAt != nil {
			t.Errorf("lifecycle called for inactive owner %s: %+v", id, observation)
		}
	}
	if snapshot := resources.Refresh(t.Context()); len(snapshot.Resources)+len(snapshot.Errors)+len(snapshot.Warnings) != 0 {
		t.Errorf("inactive composition added resource inventory: %+v", snapshot)
	}
	if snapshot := fallbacktargets.Default.SnapshotV2(t.Context(), time.Now()); !slices.Equal(snapshot.ReasonCodes, []string{"fallback_target_provider_v2_absent"}) || len(snapshot.Targets) != 0 {
		t.Errorf("inactive composition registered a fallback target provider: %+v", snapshot)
	}
}
