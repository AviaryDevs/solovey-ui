//go:build linux

package openwrt

import (
	"os"
	"time"

	"github.com/AviaryDevs/solovey-ui/deploy/openwrt/storageauthority"
)

// ProductionPreservationEnvironment derives only the fixed destination facts
// needed by the OpenWrt deployment owner.
func ProductionPreservationEnvironment() PreservationEnvironment {
	return PreservationEnvironment{InspectDurableState: func(databaseFolder string, required uint64) (DurableStateEvidence, error) {
		if databaseFolder != DefaultDatabaseFolder {
			return DurableStateEvidence{}, ErrUnprovenDurableState
		}
		return InspectDatabaseDurableState(required)
	}, SyncDirectory: storageauthority.SyncDirectory, RemoveFile: os.Remove, Now: time.Now}
}
