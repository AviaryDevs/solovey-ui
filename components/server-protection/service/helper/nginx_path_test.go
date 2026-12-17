package helper

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNginxContractRejectsTraversalSymlinksAndArbitraryPayload(t *testing.T) {
	root, candidatePath, revision, candidateSHA := nginxTestRoot(t)
	identity := BinaryIdentity{Path: "/usr/sbin/nginx", TargetPath: "/usr/sbin/nginx", Device: 1, Inode: 2, Size: 1024, Mode: 0o755, Digest: strings.Repeat("a", 64)}
	for name, path := range map[string]string{"traversal": "../candidate.conf", "absolute": filepath.Join(root.Path(), "revisions", "candidate.conf"), "arbitrary": "../../etc/nginx/nginx.conf"} {
		t.Run(name, func(t *testing.T) {
			request := Request{ProtocolVersion: ProtocolVersion, Correlation: Correlation{OperationID: "operation-path", InstanceID: "instance", LockRevision: 1}, Operation: OperationNginxValidate, NginxValidate: &NginxValidateRequest{CandidatePath: path, ExpectedRevision: revision, ExpectedSHA256: candidateSHA, ExpectedBinary: identity}}
			if err := ValidateRequest(request, root); !errors.Is(err, ErrManagedPathForbidden) {
				t.Fatalf("path %q err=%v", path, err)
			}
		})
	}
	link := filepath.Join(root.Path(), "candidate-link.conf")
	target, _ := root.Resolve(candidatePath, true)
	if err := os.Symlink(target, link); err == nil {
		request := Request{ProtocolVersion: ProtocolVersion, Correlation: Correlation{OperationID: "operation-link", InstanceID: "instance", LockRevision: 1}, Operation: OperationNginxValidate, NginxValidate: &NginxValidateRequest{CandidatePath: "candidate-link.conf", ExpectedRevision: revision, ExpectedSHA256: candidateSHA, ExpectedBinary: identity}}
		if err := ValidateRequest(request, root); !errors.Is(err, ErrManagedPathForbidden) {
			t.Fatalf("symlink candidate accepted: %v", err)
		}
	}
	malformed := Request{ProtocolVersion: ProtocolVersion, Correlation: Correlation{OperationID: "operation-shape", InstanceID: "instance", LockRevision: 1}, Operation: OperationNginxReload, NginxReload: &NginxReloadRequest{ExpectedRevision: revision, ExpectedSHA256: candidateSHA, ExpectedBinary: identity}, NFTValidate: &NFTValidateRequest{CandidatePath: candidatePath, ExpectedRevision: revision, ExpectedSHA256: candidateSHA}}
	if err := ValidateRequest(malformed, root); err == nil || !strings.Contains(err.Error(), "exactly one typed") {
		t.Fatalf("arbitrary second payload accepted: %v", err)
	}
	t.Run("symlink parent", func(t *testing.T) {
		realDir := filepath.Join(root.Path(), "real-parent")
		if err := os.MkdirAll(realDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(realDir, "candidate.conf"), []byte("# generated\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realDir, filepath.Join(root.Path(), "linked-parent")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		request := Request{ProtocolVersion: ProtocolVersion, Correlation: Correlation{OperationID: "operation-parent", InstanceID: "instance", LockRevision: 1}, Operation: OperationNginxValidate, NginxValidate: &NginxValidateRequest{CandidatePath: "linked-parent/candidate.conf", ExpectedRevision: revision, ExpectedSHA256: candidateSHA, ExpectedBinary: identity}}
		if err := ValidateRequest(request, root); !errors.Is(err, ErrManagedPathForbidden) {
			t.Fatalf("symlink parent accepted: %v", err)
		}
	})
}

func nginxTestRoot(t *testing.T) (ManagedRoot, string, string, string) {
	t.Helper()
	rootPath := filepath.Join(testManagedBase(t), ".runtime", "server-protection")
	if err := os.MkdirAll(filepath.Join(rootPath, "revisions", "operation-nginx"), 0o700); err != nil {
		t.Fatal(err)
	}
	candidate := []byte("# generated\n")
	relative := "revisions/operation-nginx/candidate.conf"
	if err := os.WriteFile(filepath.Join(rootPath, filepath.FromSlash(relative)), candidate, 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := NewManagedRoot(testRuntimeAuthorityForRoot(t, rootPath))
	if err != nil {
		t.Fatal(err)
	}
	return root, relative, strings.Repeat("c", 64), sha256Hex(candidate)
}
