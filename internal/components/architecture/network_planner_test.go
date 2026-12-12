package architecture

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestComponentNetworkAdapterEntrypointsAreBrokerScoped(t *testing.T) {
	for _, fixture := range []struct {
		path, alias, expression string
		blocked                 bool
	}{
		{"components/example/feature.go", "n", "n.NewEngine", true},
		{"components/example/feature.go", "alias", "alias.NewEngineWithExecutor", true},
		{"components/example/feature.go", "cleanup", "cleanup.RemoveManagedTableForPackageRemoval", true},
		{"components/example/feature.go", ".", "NewEngine", true},
		{"components/server-protection/service/helper/engine.go", "n", "n.NewEngine", true},
		{"components/server-protection/service/helper/network_adapter.go", "n", "n.RemoveManagedTableForPackageRemoval", false},
		{"components/server-protection/service/firewall/preview.go", "n", "n.RenderCanonicalProtection", false},
	} {
		source := "package fixture\nimport " + fixture.alias + " \"" + platformNFTAdapter + "\"\nvar selected = " + fixture.expression
		file, err := parser.ParseFile(token.NewFileSet(), fixture.path, source, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, forbidden := inspectFoundationFile(fixture.path, file)
		if (len(forbidden) != 0) != fixture.blocked {
			t.Fatalf("%s %s: forbidden=%v", fixture.path, fixture.expression, forbidden)
		}
	}
}

func TestProtectionHelperExecutionStaysBehindTheExistingBroker(t *testing.T) {
	for _, fixture := range []struct {
		path, alias string
		blocked     bool
	}{
		{protectionHelperDir + "engine.go", "h", false},
		{protectionHelperDir + "client.go", "h", true},
		{protectionHelperDir + "engine.go", ".", true},
		{"components/server-protection/service/firewall/workflow.go", "h", true},
		{"web/controller/settings.go", "h", true},
	} {
		expression := "h.NewContractEngine"
		if fixture.alias == "." {
			expression = "NewContractEngine"
		}
		source := "package fixture\nimport " + fixture.alias + " \"" + protectionHelperBinding + "\"\nvar bind = " + expression
		file, err := parser.ParseFile(token.NewFileSet(), fixture.path, source, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, forbidden := inspectFoundationFile(fixture.path, file)
		if (len(forbidden) != 0) != fixture.blocked {
			t.Fatalf("%s (%s): forbidden=%v", fixture.path, fixture.alias, forbidden)
		}
	}
	for _, retired := range []string{"nginx_backend.go", "nginx_listener_linux.go", "nginx_listener_other.go", "nginx_identity_unix.go", "nginx_identity_windows.go"} {
		path := filepath.Join(moduleRoot(t), filepath.FromSlash(protectionHelperDir), retired)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("retired nginx implementation returned: %s (%v)", path, err)
		}
	}
}

func TestRetiredNetworkAdaptersStayAbsent(t *testing.T) {
	root := moduleRoot(t)
	for _, name := range []string{"nft_backend.go", "nft_semantics.go", "nft_rollback.go"} {
		for _, directory := range []string{filepath.Join("components", "server-protection", "service", "helper"), filepath.Join("network", "nftables")} {
			path := filepath.Join(root, directory, name)
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("retired network implementation returned: %s (%v)", path, err)
			}
		}
	}
}

// The migrated writer budget is zero. Allocation names and nft source must
// remain in the Core Mechanism; Components submit typed intent to its adapter.
func TestComponentsDoNotAllocateOrRenderHostNetworkResources(t *testing.T) {
	for _, directory := range []string{filepath.Join(moduleRoot(t), "components"), protectionSourcePath(t, ".")} {
		walkGoFiles(t, directory, func(path string) {
			if strings.HasSuffix(path, "_test.go") {
				return
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, token := range []string{"solovey_protection", "solovey_endpoint_", "table inet ", "delete table ", "flush ruleset"} {
				if strings.Contains(string(data), token) {
					t.Errorf("Component host-network writer/allocation budget exceeded in %s: %q", path, token)
				}
			}
		})
	}
}

func TestNetworkPlannerHasNoComponentOrPolicyDependency(t *testing.T) {
	root := moduleRoot(t)
	if _, err := os.Stat(filepath.Join(root, "network", "nftables")); !os.IsNotExist(err) {
		t.Fatalf("Product still has an editable nftables binding: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "network", "planner")); !os.IsNotExist(err) {
		t.Fatalf("Product still has an editable Planner: %v", err)
	}
	const runtimeModule = "github.com/AviaryDevs/solovey-runtime"
	cmd := exec.Command("go", "list", "-json", "-find", runtimeModule+"/network/planner")
	cmd.Dir = root
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Module *struct {
			Path, Dir, Version string
			Replace            *struct{ Path string }
		}
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		t.Fatal(err)
	}
	selected := pkg.Module
	if selected == nil || selected.Path != runtimeModule || selected.Version == "" || selected.Replace != nil || !filepath.IsAbs(selected.Dir) {
		t.Fatalf("expected the pinned Runtime module: %+v", selected)
	}
	assertNoImports(t, selected.Dir, []string{"network/planner"}, []string{modulePath, backendModulePath, protectionSourceModule}, "Planner ownership")
	walkGoFiles(t, filepath.Join(selected.Dir, "network", "planner"), func(path string) {
		if strings.HasSuffix(path, "_test.go") {
			return
		}
		for _, imported := range fileImports(t, path) {
			if imported == "os/exec" || imported == "os" {
				t.Errorf("pure Planner acquired platform mutation authority in %s", path)
			}
		}
	})
}
