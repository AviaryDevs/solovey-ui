package helper

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-platform/mountevidence"
	"github.com/AviaryDevs/solovey-ui/componenthost/deploymentidentity"
	protectionruntime "github.com/AviaryDevs/solovey-ui/components/server-protection/runtimecontract"
)

func TestPathTraversalRejected(t *testing.T) {
	root := testManagedRoot(t)
	if _, err := root.Resolve(`..\outside`, false); err == nil || !strings.Contains(err.Error(), "traversal") {
		t.Fatalf("path traversal was not rejected: %v", err)
	}
}

func TestSymlinkEscapeRejectedByResolvedPathContract(t *testing.T) {
	root := testManagedRoot(t)
	inside := filepath.Join(root.Path(), "escape")
	outside := filepath.Join(filepath.Dir(filepath.Dir(root.Path())), "outside")
	eval := func(path string) (string, error) {
		if filepath.Clean(path) == filepath.Clean(inside) {
			return outside, nil
		}
		return filepath.EvalSymlinks(path)
	}
	if _, err := root.resolve("escape", true, eval); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("resolved symlink escape was not rejected: %v", err)
	}
}

func TestManagedRootSymlinkEscapeRejected(t *testing.T) {
	base := testManagedBase(t)
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	runtimeDir := filepath.Join(base, ".runtime")
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	rootPath := filepath.Join(runtimeDir, "server-protection")
	if err := os.Symlink(outside, rootPath); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation is unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if _, err := NewManagedRoot(testRuntimeAuthorityForRoot(t, rootPath)); !errors.Is(err, ErrManagedPathForbidden) {
		t.Fatalf("managed-root symlink escape was not rejected: %v", err)
	}
}

func TestResolvedManagedRootShapeRejectsEscape(t *testing.T) {
	rootPath := filepath.Join(testManagedBase(t), ".runtime", "server-protection")
	authority := testRuntimeAuthorityForRoot(t, rootPath)
	if err := validateResolvedManagedRoot(authority, filepath.Join(t.TempDir(), "outside")); !errors.Is(err, ErrManagedPathForbidden) {
		t.Fatalf("resolved managed-root escape was accepted: %v", err)
	}
	if err := validateResolvedManagedRoot(authority, rootPath); err != nil {
		t.Fatalf("canonical managed-root shape was rejected: %v", err)
	}
}

func TestOpenWrtInstalledAuthorityIsAcceptedAsExactManagedRoot(t *testing.T) {
	authority := testOpenWrtRuntimeAuthority(t)
	root, err := newManagedRoot(authority,
		func(path string) (os.FileInfo, error) {
			if path != protectionruntime.OpenWrtRuntimeRoot {
				t.Fatalf("helper inspected root %q", path)
			}
			return managedRootDirectoryInfo{}, nil
		},
		func(path string) (string, error) { return path, nil },
		func() error { return nil },
	)
	if err != nil || root.Path() != authority.Path() {
		t.Fatalf("OpenWrt helper managed root = %q, authority = %#v, err = %v", root.Path(), authority, err)
	}
}

func TestOversizedOutputIsTruncatedWithoutShortWrite(t *testing.T) {
	buffer := &boundedBuffer{limit: 8}
	value := bytes.Repeat([]byte("x"), 32)
	written, err := buffer.Write(value)
	if err != nil || written != len(value) {
		t.Fatalf("bounded writer returned a short write: written=%d err=%v", written, err)
	}
	if buffer.buffer.Len() != 8 || !buffer.truncated {
		t.Fatalf("bounded output was not truncated: len=%d truncated=%v", buffer.buffer.Len(), buffer.truncated)
	}
}

func testManagedRoot(t *testing.T) ManagedRoot {
	t.Helper()
	path := filepath.Join(testManagedBase(t), ".runtime", "server-protection")
	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatal(err)
	}
	root, err := NewManagedRoot(testRuntimeAuthorityForRoot(t, path))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func testManagedBase(t *testing.T) string {
	t.Helper()
	// A Windows temporary directory can be under a junction or a short name.
	// Canonicalize its real parent, never the managed-root candidate itself.
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func testRuntimeAuthorityForRoot(t testing.TB, rootPath string) protectionruntime.RuntimeRootAuthority {
	t.Helper()
	base := filepath.Dir(filepath.Dir(filepath.Clean(rootPath)))
	authority, err := protectionruntime.RootAuthorityForDatabaseFolder(filepath.Join(base, "db"))
	if err != nil {
		t.Fatal(err)
	}
	if authority.Path() != filepath.Clean(rootPath) {
		t.Fatalf("test runtime authority = %q, root = %q", authority.Path(), rootPath)
	}
	return authority
}

func testOpenWrtRuntimeAuthority(t testing.TB) protectionruntime.RuntimeRootAuthority {
	t.Helper()
	const instance = "00112233-4455-4677-8899-aabbccddeeff"
	source := "src-" + strings.Repeat("1", 64)
	artifact := "art-" + strings.Repeat("2", 64)
	deployment := "dep-" + strings.Repeat("3", 64)
	binding, err := protectionruntime.BindOpenWrt(protectionruntime.OpenWrtInstalled(), instance, source, artifact, deployment)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := deploymentidentity.NewProcdV1(instance, source, artifact, deployment, binding.ContractRevision, binding.BindingRevision,
		"solovey-ui-panel", "solovey-ui", "panel", "/usr/lib/solovey-ui/solovey-ui", strings.Repeat("4", 64), 997, 997)
	if err != nil {
		t.Fatal(err)
	}
	runtimeRoot, err := protectionruntime.InstalledOpenWrtRuntimeRoot(owner, testOpenWrtMountProof(t))
	if err != nil {
		t.Fatal(err)
	}
	expected, err := deploymentidentity.ExpectedProcdApplicationOwner(owner)
	if err != nil {
		t.Fatal(err)
	}
	projection, err := deploymentidentity.NewInstalledApplicationOwnerProjection(deploymentidentity.InstalledApplicationBackendProcd, expected)
	if err != nil {
		t.Fatal(err)
	}
	authority, err := protectionruntime.InstalledRuntimeRootAuthority(runtimeRoot, projection)
	if err != nil {
		t.Fatal(err)
	}
	return authority
}

func testOpenWrtMountProof(t testing.TB) protectionruntime.RuntimeMountProofV1 {
	t.Helper()
	root := protectionruntime.OpenWrtRuntimeRoot
	fact, err := mountevidence.Parse([]byte(fmt.Sprintf("41 36 0:41 / %s rw - tmpfs tmpfs rw\n", root)), root)
	if err == nil {
		fact, err = mountevidence.BindStatfs(fact, root, false, 0x01021994)
	}
	if err != nil {
		t.Fatal(err)
	}
	proof, err := protectionruntime.NewRuntimeMountProof(root, protectionruntime.RuntimeMountVolatile, fact)
	if err != nil {
		t.Fatal(err)
	}
	return proof
}

type managedRootDirectoryInfo struct{}

func (managedRootDirectoryInfo) Name() string       { return "server-protection" }
func (managedRootDirectoryInfo) Size() int64        { return 0 }
func (managedRootDirectoryInfo) Mode() os.FileMode  { return os.ModeDir | 0o700 }
func (managedRootDirectoryInfo) ModTime() time.Time { return time.Time{} }
func (managedRootDirectoryInfo) IsDir() bool        { return true }
func (managedRootDirectoryInfo) Sys() any           { return nil }
