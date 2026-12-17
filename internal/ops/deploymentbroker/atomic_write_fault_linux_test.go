//go:build linux

package deploymentbroker

import "os"

type checkpointFaultAtomicFile struct {
	*os.File
	faultAt string
	fault   error
}

func (f *checkpointFaultAtomicFile) Write(data []byte) (int, error) {
	if f.faultAt == "write" {
		return 0, f.fault
	}
	return f.File.Write(data)
}

func (f *checkpointFaultAtomicFile) Sync() error {
	if f.faultAt == "sync" {
		return f.fault
	}
	return f.File.Sync()
}

func (f *checkpointFaultAtomicFile) Close() error {
	err := f.File.Close()
	if f.faultAt == "close" && err == nil {
		return f.fault
	}
	return err
}
