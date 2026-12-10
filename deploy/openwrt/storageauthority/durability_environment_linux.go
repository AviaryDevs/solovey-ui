//go:build linux

package storageauthority

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	configstorage "github.com/AviaryDevs/solovey-ui/config/storage"
	"github.com/AviaryDevs/solovey-ui/internal/ops/mountevidence"
)

func RefreshDatabaseDurabilityProof() (DatabaseDurabilityProofV3, error) {
	if os.Geteuid() != 0 {
		return DatabaseDurabilityProofV3{}, errors.New("OpenWrt durability proof writer requires root")
	}
	selection, err := LoadStorageSelection()
	if err != nil {
		return DatabaseDurabilityProofV3{}, err
	}
	proof, err := CreateDatabaseDurabilityProof(selection.DatabaseFolder(), productionDurabilityEnvironmentFor(selection))
	if err != nil {
		return DatabaseDurabilityProofV3{}, err
	}
	data, err := json.Marshal(proof)
	if err != nil || len(data)+1 > MaxDurabilityProofBytes {
		return DatabaseDurabilityProofV3{}, ErrUnprovenDurableState
	}
	if err := writeDurabilityProof(append(data, '\n')); err != nil {
		return DatabaseDurabilityProofV3{}, err
	}
	return proof, nil
}

func LoadDatabaseDurabilityProof() (DatabaseDurabilityProofV3, error) {
	info, err := os.Lstat(DefaultDurabilityProofPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() <= 0 || info.Size() > MaxDurabilityProofBytes || info.Mode().Perm() != 0o444 {
		return DatabaseDurabilityProofV3{}, errors.Join(ErrUnprovenDurableState, err)
	}
	before, ok := info.Sys().(*syscall.Stat_t)
	if !ok || before.Uid != 0 || before.Gid != 0 {
		return DatabaseDurabilityProofV3{}, ErrUnprovenDurableState
	}
	file, err := os.Open(DefaultDurabilityProofPath) // #nosec G304 -- fixed package-owned proof.
	if err != nil {
		return DatabaseDurabilityProofV3{}, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, MaxDurabilityProofBytes+1))
	afterInfo, statErr := file.Stat()
	closeErr := file.Close()
	var after *syscall.Stat_t
	afterOK := false
	if statErr == nil && afterInfo != nil {
		after, afterOK = afterInfo.Sys().(*syscall.Stat_t)
	}
	if readErr != nil || statErr != nil || closeErr != nil || len(data) == 0 || len(data) > MaxDurabilityProofBytes || !afterOK ||
		before.Dev != after.Dev || before.Ino != after.Ino || before.Size != after.Size || before.Mtim != after.Mtim {
		return DatabaseDurabilityProofV3{}, errors.Join(ErrUnprovenDurableState, readErr, statErr, closeErr)
	}
	var proof DatabaseDurabilityProofV3
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&proof); err != nil || decoder.Decode(&struct{}{}) != io.EOF || proof.Validate() != nil {
		return DatabaseDurabilityProofV3{}, ErrUnprovenDurableState
	}
	selection, err := LoadStorageSelection()
	if err != nil || proof.DatabaseFolder != selection.DatabaseFolder() || (proof.Storage != nil && *proof.Storage != selection) || (proof.Storage == nil && !selection.IsDefault()) {
		return DatabaseDurabilityProofV3{}, ErrUnprovenDurableState
	}
	return proof, nil
}

func InspectDatabaseDurableState(required uint64) (DurableStateEvidence, error) {
	selection, err := LoadStorageSelection()
	if err != nil {
		return DurableStateEvidence{}, err
	}
	if configstorage.GetDBFolderPath() != selection.DatabaseFolder() {
		return DurableStateEvidence{}, ErrUnprovenDurableState
	}
	proof, err := LoadDatabaseDurabilityProof()
	if err != nil {
		return DurableStateEvidence{}, err
	}
	evidence, err := RecheckDatabaseDurabilityProof(proof, required, productionDurabilityEnvironmentFor(selection), mountevidence.AvailableBytes)
	if err != nil {
		return DurableStateEvidence{}, err
	}
	if err := SyncDirectory(selection.DatabaseFolder()); err != nil {
		return DurableStateEvidence{}, err
	}
	databasePath := configstorage.GetDBPath()
	if info, statErr := os.Lstat(databasePath); statErr == nil {
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return DurableStateEvidence{}, ErrUnprovenDurableState
		}
		file, openErr := os.OpenFile(databasePath, os.O_RDWR, 0) // #nosec G304 -- fixed profile-derived database path.
		if openErr != nil {
			return DurableStateEvidence{}, openErr
		}
		syncErr, closeErr := file.Sync(), file.Close()
		if syncErr != nil || closeErr != nil {
			return DurableStateEvidence{}, errors.Join(syncErr, closeErr)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return DurableStateEvidence{}, statErr
	}
	return evidence, nil
}

func productionDurabilityEnvironment() DurabilityEnvironment {
	return productionDurabilityEnvironmentFor(StorageSelection{})
}

func productionDurabilityEnvironmentFor(selection StorageSelection) DurabilityEnvironment {
	observe := mountevidence.Observe
	if !selection.IsDefault() {
		observe = mountevidence.ObserveUniqueMount
	}
	return DurabilityEnvironment{
		Observe: observe, ObserveLabel: mountevidence.ObserveOverlayLabel,
		PersistenceAuthority: SelectedPersistenceAuthority(),
		Storage:              selection, ObserveBlockSource: observeBlockSource,
	}
}

func writeDurabilityProof(data []byte) error {
	directory := filepath.Dir(DefaultDurabilityProofPath)
	parent, err := os.Lstat(directory)
	if err != nil || !parent.IsDir() || parent.Mode()&os.ModeSymlink != 0 || parent.Mode().Perm()&0o022 != 0 {
		return errors.Join(ErrUnprovenDurableState, err)
	}
	parentStat, ok := parent.Sys().(*syscall.Stat_t)
	if !ok || parentStat.Uid != 0 || parentStat.Gid != 0 {
		return ErrUnprovenDurableState
	}
	temporary := DefaultDurabilityProofPath + ".incoming"
	if info, statErr := os.Lstat(temporary); statErr == nil {
		if !info.Mode().IsRegular() {
			return ErrUnprovenDurableState
		}
		if err := os.Remove(temporary); err != nil {
			return err
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o444)
	if err != nil {
		return err
	}
	// The reader requires this exact public mode, regardless of caller umask.
	if err := file.Chmod(0o444); err != nil {
		_ = file.Close()
		_ = os.Remove(temporary)
		return err
	}
	_, writeErr := file.Write(data)
	syncErr, closeErr := file.Sync(), file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		_ = os.Remove(temporary)
		return errors.Join(writeErr, syncErr, closeErr)
	}
	if err := os.Chown(temporary, 0, 0); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	if err := os.Rename(temporary, DefaultDurabilityProofPath); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return SyncDirectory(directory)
}

// SyncDirectory completes publication on the selected package-owned storage.
func SyncDirectory(name string) error {
	directory, err := os.Open(name) // #nosec G304 -- fixed package-owned directory.
	if err != nil {
		return err
	}
	err = directory.Sync()
	return errors.Join(err, directory.Close())
}
