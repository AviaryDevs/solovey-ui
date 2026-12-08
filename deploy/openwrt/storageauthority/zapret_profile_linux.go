//go:build linux && !minimal

package storageauthority

import "path/filepath"

// ReadProcdZapretProfile uses the same explicit storage selection and live
// mount authority as the package. The broker authenticates the file and its
// ancestors; the mount ID passed to it binds the opened file to that authority.
func ReadProcdZapretProfile(defaultPath string, read func(path string, mountID uint64) ([]byte, error)) ([]byte, error) {
	selection, err := LoadStorageSelection()
	if err != nil {
		return nil, err
	}
	return readProcdZapretProfile(defaultPath, read, selection, LoadDatabaseDurabilityProof, productionDurabilityEnvironmentFor(selection))
}

func readProcdZapretProfile(defaultPath string, read func(path string, mountID uint64) ([]byte, error), selection StorageSelection,
	loadProof func() (DatabaseDurabilityProofV3, error), env DurabilityEnvironment,
) ([]byte, error) {
	if selection.IsDefault() {
		return read(defaultPath, 0)
	}
	proof, err := loadProof()
	if err != nil || proof.Validate() != nil || proof.Storage == nil || *proof.Storage != selection {
		return nil, ErrUnprovenDurableState
	}
	databaseMount, err := validateSelectedMount(selection, proof.DatabaseFolder, env)
	if err != nil || databaseMount.Revision != proof.DatabaseMount.Revision {
		return nil, ErrUnprovenDurableState
	}
	// Do not put privileged policy in the Panel-writable database directory.
	target := filepath.Join(selection.Root(), "zapret.json")
	before, err := validateSelectedMount(selection, target, env)
	if err != nil || !before.SameMount(proof.DatabaseMount) {
		return nil, ErrUnprovenDurableState
	}
	data, err := read(target, before.MountID)
	if err != nil {
		return nil, err
	}
	after, err := validateSelectedMount(selection, target, env)
	if err != nil || after.Revision != before.Revision {
		return nil, ErrUnprovenDurableState
	}
	return data, nil
}
