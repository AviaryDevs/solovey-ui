package service

import (
	"reflect"
	"testing"
	"unsafe"

	coreruntime "github.com/AviaryDevs/solovey-runtime/core/runtime"
)

type recordingConfigCoreLifecycle struct {
	calls      []string
	startErr   error
	restartErr error
}

func (r *recordingConfigCoreLifecycle) startCoreLocked(force bool) error {
	if force {
		r.calls = append(r.calls, "start:force")
	} else {
		r.calls = append(r.calls, "start")
	}
	return r.startErr
}

func (r *recordingConfigCoreLifecycle) restartCoreLocked() error {
	r.calls = append(r.calls, "restart")
	return r.restartErr
}

func runningCoreForConfigSaveTest(t *testing.T) *coreruntime.Core {
	t.Helper()
	coreInstance := coreruntime.NewCore()
	setUnexportedFieldForConfigSaveTest(reflect.ValueOf(coreInstance).Elem().FieldByName("isRunning"), reflect.ValueOf(true))
	return coreInstance
}

func setUnexportedFieldForConfigSaveTest(field reflect.Value, value reflect.Value) {
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(value)
}
