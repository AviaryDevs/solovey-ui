package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/AviaryDevs/solovey-backend/realtime"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	"github.com/AviaryDevs/solovey-ui/service/failover"
)

func newTestFailoverJob(now func() time.Time, probe func(string) bool, active *string, switches *[]string) *FailoverJob {
	return &FailoverJob{
		monitor: shared.NewMonitor(now),
		now:     now,
		probe:   func(_ context.Context, tag, _ string) bool { return probe(tag) },
		activeMember: func(string) (string, bool) {
			return *active, true
		},
		switchMember: func(_, target string) error {
			*switches = append(*switches, target)
			*active = target
			return nil
		},
	}
}

func TestFailoverJobPublishesLiveStatus(t *testing.T) {
	now := time.Unix(1000, 0)
	active := "a"
	var switches []string
	job := newTestFailoverJob(func() time.Time { return now }, func(tag string) bool { return tag == "b" }, &active, &switches)
	group := shared.Group{Tag: "g", Members: []string{"a", "b"}, ProbeTarget: "https://example.com", Interval: 30 * time.Second, Hysteresis: 1, Enabled: true}
	events := make(chan realtime.Event, 1)
	unregister := realtime.Register(&realtime.ClientHandle{
		User:   "test",
		IP:     "127.0.0.1",
		Scope:  realtime.ScopeRead,
		SendCh: events,
	})
	defer unregister()

	job.runGroup(nil, group, "")

	select {
	case event := <-events:
		if event.Type != realtime.TopicFailoverStatus {
			t.Fatalf("event.Type = %s, want %s", event.Type, realtime.TopicFailoverStatus)
		}
		status, ok := event.Payload.(failover.StatusEntry)
		if !ok {
			t.Fatalf("payload type = %T, want failover.StatusEntry", event.Payload)
		}
		if status.Tag != "g" || status.Active != "b" || status.AllDown {
			t.Fatalf("status = %#v", status)
		}
		if len(status.Members) != 2 || status.Members[0].Healthy || !status.Members[1].Healthy {
			t.Fatalf("members = %#v", status.Members)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for failover live status event")
	}
}
