package architecture

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPortableSubscriptionSourceHasNoBackendAuthority(t *testing.T) {
	root := moduleRoot(t)
	source := selectedSubscriptionSource(t, root)
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, violation := range subscriptionSourceViolations(filepath.ToSlash(relative), file) {
			t.Errorf("%s: %s", violation, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Pure header naming is not transport authority. Track HTTP symbol uses,
// including method expressions and function values, rather than calls alone.
func subscriptionSourceViolations(relative string, file *ast.File) []string {
	var violations []string
	imports := map[string]string{}
	for _, spec := range file.Imports {
		name, _ := strconv.Unquote(spec.Path.Value)
		alias := filepath.Base(name)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		imports[alias] = name
		allowedOwner := strings.HasPrefix(name, "github.com/AviaryDevs/solovey-host/") || strings.HasPrefix(name, subscriptionSourceModule+"/")
		forbiddenStandard := name == "os" || name == "syscall" || name == "net" || name == "database/sql" || strings.HasPrefix(name, "os/") || strings.HasPrefix(name, "net/") && name != "net/http" && name != "net/url"
		if !allowedOwner && (strings.Contains(strings.Split(name, "/")[0], ".") || forbiddenStandard) {
			violations = append(violations, "portable source imports Backend/execution dependency "+name)
		}
		if name == "net/http" && (alias == "." || alias == "_") {
			violations = append(violations, "portable source hides an HTTP dependency")
		}
	}
	for _, decl := range file.Decls {
		if f, ok := decl.(*ast.FuncDecl); ok && f.Name.Name == "init" {
			violations = append(violations, "source import starts activity")
		}
	}
	admittedSelectors := map[*ast.SelectorExpr]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Field:
			// Keep the typed handle carried by the two existing transport ports.
			// Creating a client, accessing its methods, or keeping a separate
			// package level client are not part of that data contract.
			if relative == "domain/fetch.go" && len(n.Names) == 1 && n.Names[0].Name == "OutboundClient" {
				if ptr, ok := n.Type.(*ast.StarExpr); ok {
					if sel, ok := ptr.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Client" {
						admittedSelectors[sel] = true
					}
				}
			}
		case *ast.KeyValueExpr:
			key, keyed := n.Key.(*ast.Ident)
			value, selected := n.Value.(*ast.SelectorExpr)
			if relative == "domain/fetch.go" && keyed && key.Name == "OutboundClient" && selected && value.Sel.Name == "OutboundClient" {
				admittedSelectors[value] = true
			}
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
				if sel.Sel.Name == "Do" {
					violations = append(violations, "feature bypasses Backend HTTP transport")
				}
				if relative == "domain/source_headers.go" && sel.Sel.Name == "CanonicalHeaderKey" {
					admittedSelectors[sel] = true
				}
			}
		case *ast.SelectorExpr:
			if n.Sel.Name == "OutboundClient" && !admittedSelectors[n] {
				violations = append(violations, "feature does not forward the client through the Backend transport port")
			}
			if qualifier, ok := n.X.(*ast.Ident); ok && imports[qualifier.Name] == "net/http" &&
				n.Sel.Name != "Header" && !admittedSelectors[n] {
				violations = append(violations, "feature uses HTTP execution outside the Backend transport: "+n.Sel.Name)
			}
		}
		return true
	})
	return violations
}

func TestSubscriptionSourceRejectsHTTPAuthorityAndPermitsHeaderValues(t *testing.T) {
	for _, tc := range []struct {
		name, path, src string
		wantViolation   bool
	}{
		{"canonical key", "domain/source_headers.go", `import h "net/http"; func key(s string) string { return h.CanonicalHeaderKey(s) }`, false},
		{"transport port", "domain/fetch.go", `import "net/http"; type Request struct { OutboundClient *http.Client; Headers http.Header }`, false},
		{"direct call", "domain/source_headers.go", `import "net/http"; func send() { http.Get("not-used") }`, true},
		{"function value", "domain/source_headers.go", `import h "net/http"; var run = h.Get`, true},
		{"default client", "domain/fetch.go", `import h "net/http"; var client = h.DefaultClient`, true},
		{"constructed client", "domain/fetch.go", `import "net/http"; var client = &http.Client{}`, true},
		{"transport invocation", "domain/fetch.go", `import "net/http"; type Request struct { OutboundClient *http.Client }; func send(r Request) { r.OutboundClient.Do(nil) }`, true},
		{"transport forwarding", "domain/fetch.go", `import "net/http"; type Request struct { OutboundClient *http.Client }; func forward(r Request) Request { return Request{OutboundClient: r.OutboundClient} }`, false},
		{"transport method value", "domain/fetch.go", `import "net/http"; type Request struct { OutboundClient *http.Client }; func send(r Request) { run := r.OutboundClient.Get; run("not-used") }`, true},
		{"dot import", "domain/source_headers.go", `import . "net/http"; var run = Get`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), tc.path, "package fixture; "+tc.src, 0)
			if err != nil {
				t.Fatal(err)
			}
			if violations := subscriptionSourceViolations(tc.path, file); (len(violations) != 0) != tc.wantViolation {
				t.Fatalf("violations=%v, want violation=%t", violations, tc.wantViolation)
			}
		})
	}
}

const subscriptionSourceModule = "github.com/AviaryDevs/solovey-component-remote-outbound-subscriptions"

func selectedSubscriptionSource(t *testing.T, root string) string {
	t.Helper()
	command := exec.Command("go", "list", "-m", "-json", subscriptionSourceModule)
	command.Dir = root
	data, err := command.Output()
	if err != nil {
		t.Fatalf("selected subscription source unavailable: %v", err)
	}
	var metadata struct {
		Path, Dir, Version string
		Replace            json.RawMessage
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Path != subscriptionSourceModule || !filepath.IsAbs(metadata.Dir) || metadata.Version == "" || len(metadata.Replace) != 0 {
		t.Fatalf("subscription source is not an immutable selected module: %s", data)
	}
	return metadata.Dir
}

func TestSubscriptionFeatureHasOneEditableSource(t *testing.T) {
	root := moduleRoot(t)
	for _, relative := range []string{"source", "frontend"} {
		directory := filepath.Join(root, "components/remote-outbound-subscriptions", relative)
		if _, err := os.Stat(directory); os.IsNotExist(err) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		t.Errorf("retired editable subscription source returned: %s", directory)
	}
}
