package resourcepressure

import (
	domain "github.com/AviaryDevs/solovey-host/resourcepressure"
	"testing"
)

func TestPressureAdmissionPreservesSecurityStatusAndRecovery(t *testing.T) {
	for _, class := range []string{"essential", "recovery_essential", "interactive", "status", "security_critical"} {
		if decision := Decide(domain.StateCritical, class); !decision.Allowed {
			t.Fatalf("critical pressure blocked %s: %#v", class, decision)
		}
	}
	for _, class := range []string{"heavy_mutation", "expensive", "optional", "bounded_component", "configuration"} {
		decision := Decide(domain.StateCritical, class)
		if decision.Allowed || decision.RetryAfter <= 0 {
			t.Fatalf("critical pressure admitted %s: %#v", class, decision)
		}
	}
	if decision := Decide(domain.StateUnknown, "heavy_mutation"); decision.Allowed {
		t.Fatal("unknown pressure admitted a heavy mutation")
	}
	if decision := Decide(domain.StateRecovering, "heavy_mutation"); decision.Allowed || decision.RetryAfter == 0 {
		t.Fatalf("recovering pressure admitted a heavy mutation: %#v", decision)
	}
}

func BenchmarkPressureAdmissionLookup(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = Decide(domain.StateConstrained, "heavy_mutation")
	}
}

func TestDefaultPanelThresholdsAreValid(t *testing.T) {
	if _, err := domain.NewEvaluator(DefaultThresholds()); err != nil {
		t.Fatal(err)
	}
}
