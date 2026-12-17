package runtime

import (
	"context"
	"time"

	"github.com/AviaryDevs/solovey-backend/realtime"
	"github.com/AviaryDevs/solovey-backend/storage/model"
	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	coreruntime "github.com/AviaryDevs/solovey-runtime/core/runtime"
	entityoutbounds "github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
	logger "github.com/AviaryDevs/solovey-ui/logger"
	"github.com/AviaryDevs/solovey-ui/service"
	"github.com/AviaryDevs/solovey-ui/service/failover"
)

type FailoverJob struct {
	service.ConfigService
	ctx context.Context

	monitor *shared.Monitor
	now     func() time.Time

	probe        func(context.Context, string, string) bool
	switchMember func(string, string) error
	activeMember func(string) (string, bool)
}

func NewFailoverJob(contexts ...context.Context) *FailoverJob {
	ctx := context.Background()
	if len(contexts) > 0 && contexts[0] != nil {
		ctx = contexts[0]
	}
	return &FailoverJob{ctx: ctx, monitor: shared.NewMonitor(time.Now), now: time.Now}
}

func (j *FailoverJob) Run() {
	if err := j.context().Err(); err != nil {
		return
	}
	db := dbsqlite.DB()
	if db == nil {
		return
	}
	groups, err := entityoutbounds.LoadFailoverGroups(db)
	if err != nil {
		logger.Warning("failover: load groups: ", err)
		return
	}
	if len(groups) == 0 {
		return
	}
	core := service.DefaultRuntime().Core()
	if core == nil || !core.IsRunning() {
		return
	}
	directTag := entityoutbounds.DirectFallbackTag(db)
	for _, group := range groups {
		j.runGroup(core, group, directTag)
	}
}

func (j *FailoverJob) runGroup(core *coreruntime.Core, group shared.Group, directTag string) {
	probe := j.probe
	if probe == nil {
		probe = func(ctx context.Context, tag, target string) bool {
			return j.ConfigService.CheckOutboundWithSource(ctx, tag, target, coreruntime.ProbeSourceFailover).OK
		}
	}
	result, sampled, err := j.monitor.Tick(j.context(), group, directTag, shared.Ports{
		Probe:  probe,
		Active: func(tag string) (string, bool) { return j.active(core, tag) },
		Select: func(tag, target string) error { return j.switchTo(core, tag, target) },
		Sample: func(snapshot map[string]shared.MemberHealth) { j.persistState(group, snapshot) },
	})
	if !sampled {
		return
	}
	if err != nil {
		logger.Warning("failover: switch ", group.Tag, " -> ", result.Decision.Target, ": ", err)
	} else if result.Decision.ShouldSwitch {
		logger.Info("failover: group ", group.Tag, " -> ", result.Active, " (", result.Decision.Reason, ")")
	}
	j.publishLiveStatus(group, result.Snapshot, result.Active, result.Decision.AllDown)
	if result.AllDownEdge {
		j.alertAllDown(group)
	}
}

func (j *FailoverJob) publishLiveStatus(group shared.Group, snapshot map[string]shared.MemberHealth, active string, allDown bool) {
	entry := failover.StatusEntry{
		Tag:     group.Tag,
		Active:  active,
		AllDown: allDown,
		Members: make([]failover.MemberStatus, 0, len(group.Members)),
	}
	for priority, member := range group.Members {
		entry.Members = append(entry.Members, failover.MemberStatus{
			Tag:      member,
			Healthy:  snapshot[member].ConsecutiveUp >= 1,
			Priority: priority,
		})
	}
	realtime.Publish(realtime.TopicFailoverStatus, entry)
}

func (j *FailoverJob) alertAllDown(group shared.Group) {
	logger.Warning("failover: all members down for group ", group.Tag)
	if err := (&service.AuditService{}).Record(service.AuditEvent{
		Actor:    "system",
		Event:    "failover_all_down",
		Resource: "outbound",
		Severity: service.AuditSeverityWarn,
		Details:  map[string]any{"group": group.Tag, "members": group.Members},
	}); err != nil {
		logger.Warning("failover: all-down audit: ", err)
	}
	realtime.Publish(realtime.TopicCoreState, map[string]any{
		"warning": "failover_all_down",
		"group":   group.Tag,
	})
}

func (j *FailoverJob) context() context.Context {
	if j != nil && j.ctx != nil {
		return j.ctx
	}
	return context.Background()
}

func (j *FailoverJob) active(core *coreruntime.Core, groupTag string) (string, bool) {
	if j.activeMember != nil {
		return j.activeMember(groupTag)
	}
	return core.GroupNow(groupTag)
}

func (j *FailoverJob) switchTo(core *coreruntime.Core, groupTag, memberTag string) error {
	if j.switchMember != nil {
		return j.switchMember(groupTag, memberTag)
	}
	return core.SelectGroupMember(groupTag, memberTag)
}

func (j *FailoverJob) persistState(group shared.Group, snapshot map[string]shared.MemberHealth) {
	states := make([]model.FailoverMemberState, 0, len(group.Members))
	lastProbeAt := j.now().Unix()
	for _, member := range group.Members {
		health := snapshot[member]
		states = append(states, model.FailoverMemberState{
			GroupTag: group.Tag, MemberTag: member,
			Healthy: health.ConsecutiveUp >= 1, ConsecUp: health.ConsecutiveUp,
			ConsecDown: health.ConsecutiveDown, LastProbeAt: lastProbeAt,
		})
	}
	if err := failover.WriteMemberStates(dbsqlite.DB(), states); err != nil {
		logger.Warning("failover: persist state: ", err)
	}
}
