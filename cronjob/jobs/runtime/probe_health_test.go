package runtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	coreruntime "github.com/AviaryDevs/solovey-runtime/core/runtime"
	"github.com/AviaryDevs/solovey-ui/service"
)

func TestFailoverAdapterRecordsProbeInRuntimeOwner(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	core := coreruntime.NewCore()
	if err := core.Start([]byte(`{"outbounds":[{"type":"direct","tag":"direct"}]}`)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
	})
	job := NewFailoverJob(context.Background())
	job.ConfigService.Runtime = service.NewRuntime(core)
	job.activeMember = func(string) (string, bool) { return "direct", true }
	job.runGroup(core, shared.Group{Tag: "fixture-select", Enabled: true, Members: []string{"direct"}, ProbeTarget: server.URL, Interval: time.Minute}, "direct")
	health := core.OutboundHealthSnapshot()["direct"]
	if health.Source != coreruntime.ProbeSourceFailover || health.Status != "healthy" || health.Tag != "direct" {
		t.Fatalf("failover health lost: %#v", health)
	}
}
