//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/AviaryDevs/solovey-component-zapret/binding/nftables"
	"github.com/AviaryDevs/solovey-platform/network/routeevidence"
	"golang.org/x/sys/unix"
)

const zapretTUNAliasPrefix = "solovey-zapret:"

func prepareZapretTUN(ctx context.Context, scope routeevidence.ZapretTUNScope, egress int, mtu uint32, generation string) (*routeevidence.PreparedZapretTUN, error) {
	if !validDigest(generation) {
		return nil, errors.New("invalid installed Zapret TUN device parameters")
	}
	return routeevidence.PrepareZapretTUN(ctx, scope, egress, mtu, zapretTUNAliasPrefix+generation)
}

// A retained alias is only evidence for preflight and cannot adopt an old TUN.
func matchesZapretTUNAlias(alias, activeID string, canVerifyRetained bool) bool {
	revision, ok := strings.CutPrefix(alias, zapretTUNAliasPrefix)
	return ok && validDigest(revision) && ((activeID == "" && canVerifyRetained) || revision == activeID)
}

func checkZapretTUNAddresses(ctx context.Context, scope *routeevidence.ZapretTUNScope, activeID string,
	verifyRetained func(context.Context, *routeevidence.ZapretTUNScope) error,
) error {
	reserved, err := routeevidence.ObserveZapretTUNReservation(ctx, *scope, func(alias string) bool {
		return matchesZapretTUNAlias(alias, activeID, verifyRetained != nil)
	})
	if err != nil {
		return err
	}
	if reserved && activeID == "" {
		return verifyRetained(ctx, scope)
	}
	return nil
}

// Validate the current scope against the deny owner confirmed in the systemd
// file descriptor store. This opens only an observer and cannot adopt the TUN.
func (z *installedZapret) verifyRetainedTUN(ctx context.Context, scope *routeevidence.ZapretTUNScope, replies bool) error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	namespace, err := socketNetNSCookie(fd)
	if err != nil {
		return err
	}
	deny, err := nftables.ObserveZapretDenyTableForIngress(ctx, namespace, z.server.BootID, z.deny.port, z.deny.inode, scope, replies)
	if err != nil {
		return fmt.Errorf("previous TUN scope has no verified retained deny: %w", err)
	}
	return deny.Close()
}
