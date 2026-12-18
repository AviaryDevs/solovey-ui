package architecture

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const backendModulePath = "github.com/AviaryDevs/solovey-backend"

func backendSourcePath(t *testing.T, relative string) string {
	t.Helper()
	return immutableOwnerSourcePath(t, backendModulePath, relative)
}

func immutableOwnerSourcePath(t *testing.T, owner, relative string) string {
	t.Helper()
	command := exec.Command("go", "list", "-mod=readonly", "-m", "-json", owner)
	command.Dir = moduleRoot(t)
	command.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	data, err := command.Output()
	if err != nil {
		t.Fatalf("resolve selected %s source: %v", owner, err)
	}
	var selected struct {
		Path, Version, Dir, Sum string
		Main                    bool
		Replace                 *json.RawMessage
	}
	if err := json.Unmarshal(data, &selected); err != nil {
		t.Fatal(err)
	}
	if selected.Path != owner || selected.Version == "" || selected.Dir == "" || selected.Sum == "" || selected.Main || selected.Replace != nil {
		t.Fatalf("%s source is not an immutable downloaded module: %+v", owner, selected)
	}
	clean := filepath.Clean(filepath.FromSlash(relative))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		t.Fatal("invalid owner source path")
	}
	return filepath.Join(selected.Dir, clean)
}

func canonicalSourcePath(t *testing.T, relative string) string {
	t.Helper()
	if strings.HasPrefix(relative, "backend/") {
		return backendSourcePath(t, strings.TrimPrefix(relative, "backend/"))
	}
	return filepath.Join(moduleRoot(t), filepath.FromSlash(relative))
}

func TestProductRetiresEditableBackendAndUsesIndependentModule(t *testing.T) {
	root := moduleRoot(t)
	if _, err := os.Stat(filepath.Join(root, "backend")); !os.IsNotExist(err) {
		t.Fatalf("editable Backend source remains: %v", err)
	}
	backendSourcePath(t, "go.mod")
	checkImports := func(path string) {
		for _, imported := range fileImports(t, path) {
			if imported == modulePath+"/backend" || strings.HasPrefix(imported, modulePath+"/backend/") {
				t.Errorf("retired Backend import in %s: %s", path, imported)
			}
		}
	}
	walkProductGoFiles(t, root, checkImports)
	if err := filepath.WalkDir(filepath.Join(root, "tests", "owner-integration"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go.txt") {
			checkImports(path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
