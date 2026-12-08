//go:build linux

package openwrt

import "github.com/AviaryDevs/solovey-ui/deploy/openwrt/storageauthority"

func PrepareSelectedStorage() error { return storageauthority.PrepareSelectedStorage() }

func RefreshDatabaseDurabilityProof() (storageauthority.DatabaseDurabilityProofV3, error) {
	return storageauthority.RefreshDatabaseDurabilityProof()
}
