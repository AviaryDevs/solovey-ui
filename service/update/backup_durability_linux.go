//go:build linux

package update

import "github.com/AviaryDevs/solovey-platform/durablefs"

func syncUpdateBackupDirectory(path string) error {
	return durablefs.SyncDirectory(path)
}
