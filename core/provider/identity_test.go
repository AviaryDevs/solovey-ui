package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPanelProviderPinsMatchBuildRoots(t *testing.T) {
	if DefaultID() != "sing-box" {
		t.Fatal("Official default changed")
	}
	var pins struct {
		Sources []Source `json:"sources"`
	}
	if err := json.Unmarshal(pinsJSON, &pins); err != nil {
		t.Fatal(err)
	}
	roots := map[string]string{
		"github.com/AviaryDevs/sing-box":          "go",
		"github.com/AviaryDevs/sing-box-extended": "go.extended",
	}
	for _, source := range pins.Sources {
		root, want := roots[source.Module]
		identity := ResolveModule(source.Module, source.ProviderVersion, source.ModuleSum)
		if got := MatchesProductBuildPin(identity); got != want {
			t.Fatalf("selected build source %s = %t, want %t", source.Module, got, want)
		}
		if !want {
			continue
		}
		mods, err := os.ReadFile(filepath.Join("..", "..", root+".mod"))
		if err != nil {
			t.Fatal(err)
		}
		sums, err := os.ReadFile(filepath.Join("..", "..", root+".sum"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(mods), EngineModule+" => "+source.Module+" "+source.ProviderVersion) ||
			!strings.Contains(string(sums), source.Module+" "+source.ProviderVersion+" "+source.ModuleSum) {
			t.Fatalf("%s provider pin differs from Panel module lock", root)
		}
		delete(roots, source.Module)
	}
	if len(roots) != 0 || MatchesProductBuildPin(Resolve(nil)) {
		t.Fatal("missing expected provider or unverified source allowed")
	}
}
