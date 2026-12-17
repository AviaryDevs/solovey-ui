// Package resourcepressure defines Panel's operation classes and thresholds.
package resourcepressure

import domain "github.com/AviaryDevs/solovey-host/resourcepressure"

func DefaultThresholds() []domain.Threshold {
	return []domain.Threshold{
		{ID: "filesystem.data.free_ratio", Direction: domain.LowerIsWorse, Warning: .20, Constrained: .10, Critical: .05, Required: true},
		{ID: "filesystem.data.free_bytes", Direction: domain.LowerIsWorse, Warning: 2 << 30, Constrained: 1 << 30, Critical: 512 << 20, Required: true},
		{ID: "filesystem.data.free_inode_ratio", Direction: domain.LowerIsWorse, Warning: .10, Constrained: .05, Critical: .02},
		{ID: "filesystem.temp.free_ratio", Direction: domain.LowerIsWorse, Warning: .20, Constrained: .10, Critical: .05},
		{ID: "filesystem.temp.free_bytes", Direction: domain.LowerIsWorse, Warning: 2 << 30, Constrained: 1 << 30, Critical: 512 << 20},
		{ID: "filesystem.temp.free_inode_ratio", Direction: domain.LowerIsWorse, Warning: .10, Constrained: .05, Critical: .02},
		{ID: "sqlite.wal.bytes", Direction: domain.HigherIsWorse, Warning: 256 << 20, Constrained: 512 << 20, Critical: 1 << 30},
		{ID: "sqlite.busy.rate", Direction: domain.HigherIsWorse, Warning: .02, Constrained: .08, Critical: .20},
		{ID: "memory.used_ratio", Direction: domain.HigherIsWorse, Warning: .80, Constrained: .90, Critical: .96},
		{ID: "cgroup.memory.used_ratio", Direction: domain.HigherIsWorse, Warning: .80, Constrained: .90, Critical: .96},
		{ID: "psi.memory.some_avg10", Direction: domain.HigherIsWorse, Warning: 10, Constrained: 30, Critical: 60},
		{ID: "process.fd.used_ratio", Direction: domain.HigherIsWorse, Warning: .70, Constrained: .85, Critical: .95},
		{ID: "process.goroutines", Direction: domain.HigherIsWorse, Warning: 1500, Constrained: 4000, Critical: 8000},
		{ID: "http.active", Direction: domain.HigherIsWorse, Warning: 200, Constrained: 500, Critical: 1000},
		{ID: "audit.queue.used_ratio", Direction: domain.HigherIsWorse, Warning: .60, Constrained: .80, Critical: .95},
		{ID: "operations.heavy.active", Direction: domain.HigherIsWorse, Warning: 2, Constrained: 4, Critical: 8},
	}
}

type Admission struct {
	Allowed    bool   `json:"allowed"`
	ReasonCode string `json:"reasonCode"`
	RetryAfter int    `json:"retryAfterSeconds,omitempty"`
}

func Decide(state domain.State, pressureClass string) Admission {
	if pressureClass == "essential" || pressureClass == "recovery_essential" {
		return Admission{Allowed: true, ReasonCode: "essential_operation_preserved"}
	}
	switch state {
	case domain.StateCritical:
		if pressureClass == "interactive" || pressureClass == "status" || pressureClass == "security_critical" {
			return Admission{Allowed: true, ReasonCode: "critical_read_or_security_preserved"}
		}
		return Admission{ReasonCode: "resource_pressure_critical", RetryAfter: 30}
	case domain.StateConstrained:
		if pressureClass == "expensive" || pressureClass == "optional" || pressureClass == "heavy_mutation" || pressureClass == "bounded_component" {
			return Admission{ReasonCode: "resource_pressure_constrained", RetryAfter: 10}
		}
	case domain.StateWarning:
		if pressureClass == "optional" {
			return Admission{ReasonCode: "resource_pressure_warning", RetryAfter: 5}
		}
	case domain.StateRecovering:
		if pressureClass == "expensive" || pressureClass == "optional" || pressureClass == "heavy_mutation" || pressureClass == "bounded_component" {
			return Admission{ReasonCode: "resource_pressure_recovering", RetryAfter: 15}
		}
	case domain.StateUnknown:
		if pressureClass == "heavy_mutation" {
			return Admission{ReasonCode: "resource_pressure_unknown", RetryAfter: 10}
		}
	}
	return Admission{Allowed: true, ReasonCode: "pressure_admission_allowed"}
}
