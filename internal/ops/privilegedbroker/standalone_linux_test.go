//go:build linux

package privilegedbroker

import (
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestStandaloneTransportOwnsBothFixedRolesAndRejectsCollision(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("TARGET_EVIDENCE_REQUIRED: root ownership is required for standalone namespace tests")
	}
	root := t.TempDir()
	const socketGID = 1
	if err := os.Chown(root, 0, socketGID); err != nil || os.Chmod(root, 0o750) != nil {
		t.Fatal("prepare root-owned socket fixture")
	}
	set, err := openStandaloneListeners(root, socketGID)
	if err != nil {
		t.Fatal(err)
	}
	for role, name := range map[Role]string{RolePanel: filepath.Base(DefaultSocketPath), RoleSSHProof: filepath.Base(ProofSocketPath)} {
		listener := set.Listeners[role]
		if listener == nil || listener.Addr().String() != filepath.Join(root, name) {
			t.Fatalf("role %q listener = %#v", role, listener)
		}
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("role %q socket stat: %v", role, err)
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || info.Mode().Perm() != 0o660 || stat.Uid != 0 || stat.Gid != socketGID {
			t.Fatalf("role %q socket identity is unsafe", role)
		}
	}
	if _, err := openStandaloneListeners(root, socketGID); err == nil {
		t.Fatal("second standalone broker acquired active sockets")
	}
	if err := set.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{filepath.Base(DefaultSocketPath), filepath.Base(ProofSocketPath)} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("owned socket %q remained after close", name)
		}
	}
}

func TestStandaloneTransportClosesFirstRoleIfSecondRoleCannotBind(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("TARGET_EVIDENCE_REQUIRED: root ownership is required for standalone namespace tests")
	}
	root := t.TempDir()
	const socketGID = 1
	if err := os.Chown(root, 0, socketGID); err != nil || os.Chmod(root, 0o750) != nil {
		t.Fatal("prepare root-owned socket fixture")
	}
	foreignPath := filepath.Join(root, filepath.Base(ProofSocketPath))
	if err := os.WriteFile(foreignPath, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if set, err := openStandaloneListeners(root, socketGID); err == nil || set != nil {
		_ = set.Close()
		t.Fatal("partial bind published a Panel-only listener")
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.Base(DefaultSocketPath))); !os.IsNotExist(err) {
		t.Fatalf("partial bind left the Panel socket: %v", err)
	}
	if content, err := os.ReadFile(foreignPath); err != nil || string(content) != "fixture" {
		t.Fatalf("partial bind changed the existing proof path: %q %v", content, err)
	}
}
