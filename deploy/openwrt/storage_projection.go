package openwrt

import "github.com/AviaryDevs/solovey-ui/deploy/openwrt/storageauthority"

const (
	DefaultDatabaseFolder        = storageauthority.DefaultDatabaseFolder
	DefaultOpenWrtInstanceIDPath = storageauthority.DefaultOpenWrtInstanceIDPath
	DefaultInstallRoot           = storageauthority.DefaultInstallRoot
	DefaultBrokerSocketRoot      = storageauthority.DefaultBrokerSocketRoot
	DefaultTemporaryRoot         = storageauthority.DefaultTemporaryRoot
)

var (
	ErrUnprovenDurableState     = storageauthority.ErrUnprovenDurableState
	ErrInsufficientDurableSpace = storageauthority.ErrInsufficientDurableSpace
)

type ProfileV1 = storageauthority.ProfileV1
type StorageSelection = storageauthority.StorageSelection
type DurableStateEvidence = storageauthority.DurableStateEvidence

func DefaultProfile() ProfileV1 { return storageauthority.DefaultProfile() }

func LoadStorageSelection() (StorageSelection, error) {
	return storageauthority.LoadStorageSelection()
}

func InspectDatabaseDurableState(required uint64) (DurableStateEvidence, error) {
	return storageauthority.InspectDatabaseDurableState(required)
}
