package resourcepressure

import (
	"context"
	"runtime"

	domain "github.com/AviaryDevs/solovey-host/resourcepressure"
	"github.com/AviaryDevs/solovey-platform/memoryevidence"
	"github.com/shirou/gopsutil/v4/mem"
)

// MemoryWorkspace is an on-demand budget for buffered input, not a promise
// about application RSS. Keep room for decoding and normalizing the input,
// concurrent Host services, and other allocations not charged to this limit.
func (m *Manager) MemoryWorkspace(ctx context.Context, fallback, ceiling int) int {
	if ctx.Err() != nil || m.Current().State == domain.StateCritical {
		return 0
	}
	available := ^uint64(0)
	known := false
	if memory, err := mem.VirtualMemoryWithContext(ctx); err == nil && memory.Total > 0 {
		available, known = memory.Available, true
	}
	if runtime.GOOS == "linux" {
		remaining, err := memoryevidence.ObserveWorkspaceHeadroom()
		if err == nil {
			available = min(available, remaining)
		} else {
			known = false
		}
	}
	return workspaceSize(available, known, fallback, ceiling)
}

func workspaceSize(available uint64, known bool, fallback, ceiling int) int {
	return memoryevidence.WorkspaceBudget(available, known, fallback, ceiling)
}
