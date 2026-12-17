//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"

	"golang.org/x/sys/unix"
)

func zapretPanelPeer(peer PeerIdentity, procd bool) bool {
	if peer.UID == 0 || peer.CapabilitiesOnly || !peer.hasLiveness {
		return false
	}
	if !procd {
		return peer.Supervisor == "systemd" && peer.CgroupPolicy == CgroupRequired
	}
	return peer.Supervisor == "procd" && peer.CgroupPolicy == CgroupOptional &&
		peer.ManifestClient == "panel" && peer.SupervisorRelation == ProcdRelationMain &&
		peer.PID > 1 && peer.SupervisorPID == peer.PID && peer.StartTime != "" && peer.SupervisorStart == peer.StartTime
}

func currentZapretNamespace() (uint64, error) {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return 0, err
	}
	defer unix.Close(fd)
	return socketNetNSCookie(fd)
}

// This inventory hint does not authorize a table. openDeny must still
// prove the exact checkpoint and acquire the owner before publishing grants.
func (z *installedZapret) hasRetainedDeny(ctx context.Context, peer PeerIdentity) (bool, error) {
	if !z.layout.procd() {
		return z.deny.port != 0, nil
	}
	namespace, err := currentZapretNamespace()
	if err != nil {
		return false, err
	}
	var retained bool
	err = z.journal.withLocalRecords(zapretDenyJournalResource, func(records *localRecords) error {
		r, err := z.journal.currentZapretDenyLocked(ctx, records, namespace, peer.Revision)
		retained = r.State != ""
		return err
	})
	return retained, err
}

func (z *installedZapret) retireProcdDeny(ctx context.Context, namespace uint64, peer PeerIdentity) error {
	return z.journal.retirePersistentZapretDeny(ctx, namespace, peer.Revision, nil, func(ctx context.Context) error {
		return proveZapretDrain(ctx, peer, false)
	})
}
