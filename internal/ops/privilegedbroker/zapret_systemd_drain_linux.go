//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"errors"
	"fmt"

	"github.com/AviaryDevs/solovey-platform/network/routeevidence"
	"github.com/AviaryDevs/solovey-platform/processevidence"
	"github.com/AviaryDevs/solovey-runtime/network/planner"
)

// Admission has stopped before this runs. The broker gives marked sockets
// only to the attested Panel process and keeps the deny until drain completes.
func proveZapretDrain(ctx context.Context, peer PeerIdentity, destroyOrphans bool) error {
	if err := peerAlive(peer); err != nil {
		return fmt.Errorf("cannot prove the retiring Panel socket inventory: %w", err)
	}
	switch err := processevidence.VerifyNoMarkedSocketDescriptors(ctx, peer.PID, peer.livenessFD, planner.ZapretDenyMask); {
	case errors.Is(err, processevidence.ErrMarkedSocketHeld):
		return errors.New("the Panel still holds a marked Zapret socket")
	case errors.Is(err, processevidence.ErrSocketDescriptorUnverified):
		return errors.New("cannot verify retirement of a Panel socket")
	case err != nil:
		return err
	}
	if err := peerAlive(peer); err != nil {
		return fmt.Errorf("the retiring Panel identity changed during the socket inventory: %w", err)
	}
	return inspectZapretTCPDrain(ctx, peer.UID, destroyOrphans)
}

var errZapretTCPStillDraining = routeevidence.ErrMarkedTCPStillDraining

func inspectZapretTCPDrain(ctx context.Context, ownerUID uint32, destroyOrphans bool) error {
	return routeevidence.RetireMarkedTCP(ctx, ownerUID, routeevidence.TCPMarkScope{
		Required: planner.ZapretSocketMarkBit,
		Optional: planner.ZapretMaxSerial | planner.ZapretReturnSocketBit | planner.ZapretRoutingMarkMask,
		Nonzero:  planner.ZapretMaxSerial,
	}, destroyOrphans)
}
