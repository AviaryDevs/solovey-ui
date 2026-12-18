//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/AviaryDevs/solovey-component-zapret/binding/engineinput"
	"github.com/AviaryDevs/solovey-platform/memoryevidence"
	"github.com/AviaryDevs/solovey-platform/processevidence"
)

var errZapretMemoryEvidence = errors.New("installed Zapret memory headroom could not be verified")

func checkZapretMemoryBudget(ctx context.Context, layout installedZapretLayout, command ZapretEngineCommand, activePID int) error {
	limits, err := observeZapretMemoryLimits(ctx)
	if err != nil {
		return err
	}
	// The active engine is still charged during preflight. Reserve an
	// additional working set before risking a restart; for a cold start the
	// pinned executable size is only a lower-bound proxy.
	image, err := os.Stat(layout.enginePath())
	if err != nil || image.Size() <= 0 {
		return fmt.Errorf("%w: pinned engine image size is unavailable", errZapretMemoryEvidence)
	}
	workingSet := uint64(image.Size())
	if activePID > 0 {
		peak, peakErr := processevidence.ResidentHighWater(activePID)
		if peakErr != nil {
			return fmt.Errorf("%w: active engine memory high-water mark is unavailable", errZapretMemoryEvidence)
		}
		workingSet = max(workingSet, peak)
	}
	return engineinput.AdmitReplacement(limits, workingSet, command.Args, command.Lua, command.ListFiles)
}

func observeZapretMemoryLimits(ctx context.Context) (engineinput.MemoryLimits, error) {
	observed, err := memoryevidence.ObserveExecutionHeadroom(ctx)
	if err != nil {
		return engineinput.MemoryLimits{}, fmt.Errorf("%w: %s", errZapretMemoryEvidence, err)
	}
	limits := engineinput.MemoryLimits{Hard: engineinput.Headroom{Source: "Host MemAvailable", Bytes: observed.HostAvailable}}
	if hard := observed.Cgroup.Hard; hard.Finite && hard.Bytes < limits.Hard.Bytes {
		limits.Hard = engineinput.Headroom{Source: "broker cgroup v2 memory.max", Bytes: hard.Bytes}
	}
	if high := observed.Cgroup.High; high.Finite {
		limits.Throttle = engineinput.Headroom{Source: "broker cgroup v2 memory.high", Bytes: high.Bytes}
	}
	return limits, nil
}

func reserveZapretListWorkspace(ctx context.Context) func(bytes, lines int) error {
	return engineinput.ReserveListWorkspace(ctx, observeZapretMemoryLimits)
}
