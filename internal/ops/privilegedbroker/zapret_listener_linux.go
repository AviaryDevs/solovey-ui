//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/AviaryDevs/solovey-platform/brokertransport"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"golang.org/x/sys/unix"
)

const zapretSocketRoot = zapretactivation.SocketRoot

var errZapretSocketAncestry = errors.New("socket directory for Zapret has unsafe ancestry")

func zapretSocketPath(root, generation string) string {
	return filepath.Join(root, "z-"+generation)
}

func bindZapretSocketBatch(ctx context.Context, root string, gid uint32, grants []ZapretSocketGrant) ([]*brokertransport.OwnedSocket, error) {
	endpoints := make([]*brokertransport.OwnedSocket, 0, len(grants))
	for i, grant := range grants {
		prefix, identity := "z-", grant.Generation
		if grant.managedEndpoint != "" {
			prefix, identity = "m-", grant.managedEndpoint
		}
		endpoint, err := bindZapretEndpoint(ctx, root, gid, prefix, identity, grant.procd)
		if err != nil {
			err = fmt.Errorf("cannot publish Zapret socket %d: %w", i+1, err)
			for _, bound := range endpoints {
				err = errors.Join(err, bound.Close())
			}
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, nil
}

// Only create a fresh endpoint; a previous Direct config may still refer to
// an existing path, including one with no live owner.
func bindZapretEndpoint(ctx context.Context, root string, gid uint32, prefix, generation string, procd bool) (*brokertransport.OwnedSocket, error) {
	if gid == 0 || (prefix != "z-" && prefix != "t-" && (prefix != "m-" || !procd)) || !validDigest(generation) {
		return nil, errZapretSocket
	}
	if err := brokertransport.VerifySocketDirectory(root, gid); err != nil {
		return nil, err
	}
	if err := verifyZapretSocketAncestry(root, procd); err != nil {
		return nil, err
	}
	return brokertransport.BindFreshCredentialSocket(ctx, root, prefix+generation, gid)
}

func verifyZapretSocketAncestry(root string, procd bool) error {
	parent := filepath.Dir(root)
	var stickyAncestor string
	if procd && root == zapretSocketRoot && zapretRuntimeLink("/run", "/var/run") {
		// Keep the OpenWrt runtime label. The exact base-files alias backs
		// it with /tmp/run; sticky /tmp protects its root-owned run entry.
		if !zapretRuntimeLink("/var", "tmp") {
			return errZapretSocketAncestry
		}
		parent = filepath.Join("/tmp", parent)
		stickyAncestor = "/tmp"
	}
	for dir := parent; ; dir = filepath.Dir(dir) {
		var st unix.Stat_t
		if err := unix.Lstat(dir, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != 0 {
			return errZapretSocketAncestry
		}
		if dir == stickyAncestor {
			if st.Mode&0o7777 != 0o1777 {
				return errZapretSocketAncestry
			}
		} else if st.Mode&0o022 != 0 {
			return errZapretSocketAncestry
		}
		if dir == "/" {
			return nil
		}
	}
}

func zapretRuntimeLink(path, want string) bool {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFLNK || st.Uid != 0 {
		return false
	}
	target, err := os.Readlink(path)
	return err == nil && target == want
}

// The broker owns this private directory. Reap a managed endpoint after a
// broker crash only once its generation is drained and the listener is gone.
func reapManagedZapretEndpoints(root string, gid uint32) error {
	if err := verifyZapretSocketAncestry(root, true); err != nil {
		return err
	}
	if _, err := os.Lstat(root); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := brokertransport.VerifySocketDirectory(root, gid); err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		token, managed := strings.CutPrefix(entry.Name(), "m-")
		if managed && validDigest(token) {
			if err := brokertransport.ReapStaleSocket(root, entry.Name(), gid); err != nil {
				return err
			}
		}
	}
	return nil
}
