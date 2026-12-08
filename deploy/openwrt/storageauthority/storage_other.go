//go:build !linux

package storageauthority

func LoadStorageSelection() (StorageSelection, error) { return StorageSelection{}, nil }
