package outbounds

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	hostoutbounds "github.com/AviaryDevs/solovey-host/outbounds"
	"github.com/AviaryDevs/solovey-runtime/config/baseconfig"
	"github.com/AviaryDevs/solovey-runtime/config/zapretcore"
	"github.com/AviaryDevs/solovey-runtime/core/entityapply"
	"github.com/AviaryDevs/solovey-runtime/core/transportshape"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"gorm.io/gorm"
)

const zapretOption = zapretcore.BindingOption
const zapretBindingRevisionField = "zapretBindingRevision"

var (
	ErrZapretPacketPathUnqualified   = zapretcore.ErrPacketPathUnqualified
	errZapretBindingInvalid          = zapretcore.ErrBindingInvalid
	errZapretChangeRequired          = errors.New("ZAPRET_BINDING_EDIT_REQUIRED: include the binding explicitly when editing the outbound")
	errZapretBindingRevisionConflict = errors.New("ZAPRET_BINDING_REVISION_CONFLICT: Zapret binding changed. Refresh Outbounds and reopen the editor before saving")
)

func zapretBindingRevision(row model.Outbound, raw json.RawMessage) string {
	// This precondition covers attachment intent, not unrelated protocol edits or credentials.
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%d\n%q\n%q\n%s", row.Id, row.Tag, row.Type, raw)))
}

func checkZapretBindingRevision(row model.Outbound, expected string) error {
	var fields map[string]json.RawMessage
	if len(row.Options) != 0 {
		if err := json.Unmarshal(row.Options, &fields); err != nil {
			return err
		}
	}
	if zapretBindingRevision(row, fields[zapretOption]) != expected {
		return errZapretBindingRevisionConflict
	}
	return nil
}

func zapretOptions(row model.Outbound) (map[string]json.RawMessage, *hostoutbounds.ZapretBinding, error) {
	return zapretcore.ParseBinding(row.Type, row.Tag, row.Options)
}

func zapretNativeValidationOptions(row model.Outbound) (json.RawMessage, error) {
	return zapretcore.NativeOptions(row.Type, row.Tag, row.Options)
}

func requireExplicitZapretChange(previous, candidate model.Outbound) error {
	_, binding, err := zapretOptions(previous)
	if err != nil || binding == nil {
		return err
	}
	_, incoming, err := zapretOptions(candidate)
	if err != nil {
		return err
	}
	if incoming == nil {
		return errZapretChangeRequired
	}
	return nil
}

func zapretLifecycleChange(allowed bool, rows ...model.Outbound) (*entityapply.Change, error) {
	for _, row := range rows {
		_, binding, err := zapretOptions(row)
		if err != nil {
			return nil, err
		}
		if binding != nil && binding.Enabled {
			if !allowed {
				return nil, ErrZapretPacketPathUnqualified
			}
			return &entityapply.Change{NeedsRestart: true, QuiesceCore: true, RestartReason: "Zapret binding changed"}, nil
		}
	}
	return nil, nil
}

// CheckZapretStartup validates desired intent without reserving a broker
// generation. It is also used by the component disable dependency check.
func CheckZapretStartup(db *gorm.DB, ready bool) (bool, error) {
	if !db.Migrator().HasTable(&model.Outbound{}) {
		return false, nil
	}
	var rows []model.Outbound
	if err := db.Find(&rows).Error; err != nil {
		return false, err
	}
	found := false
	for _, row := range rows {
		fields, binding, err := zapretOptions(row)
		if err != nil {
			return false, err
		}
		if binding == nil || !binding.Enabled {
			continue
		}
		if !ready || row.RemoteMissing {
			return false, fmt.Errorf("outbound %q: %w", binding.OutboundRef, ErrZapretPacketPathUnqualified)
		}
		if _, err := zapretDialBinding(fields, zapretRouteDefaults{}); err != nil {
			return false, fmt.Errorf("outbound %q: %w", binding.OutboundRef, err)
		}
		if _, err := zapretOuterSocket(row); err != nil {
			return false, fmt.Errorf("outbound %q: %w", binding.OutboundRef, err)
		}
		found = true
	}
	return found, nil
}

func zapretOuterSocket(row model.Outbound) (transportshape.OuterSocket, error) {
	socket, err := transportshape.ProjectOutbound(row.Type, row.Options)
	if err != nil {
		return socket, fmt.Errorf("%w: %s", ErrZapretPacketPathUnqualified, err)
	}
	return socket, nil
}

func zapretDialBinding(fields map[string]json.RawMessage, defaults zapretRouteDefaults) (zapretactivation.DialBinding, error) {
	return zapretcore.ProjectDial(fields, zapretcore.RouteDefaults{Mark: defaults.mark, BindInterface: defaults.bindInterface, AutoDetectInterface: defaults.autoDetectInterface})
}

// projectZapretOutbound is used outside authorized Core startup. Returning an
// error for ON is intentional: omitting A or passing its unmarked Direct to
// sing-box could select a different outbound and silently change user intent.
func projectZapretOutbound(row model.Outbound) (model.Outbound, error) {
	return projectZapretOptions(row, false)
}

func projectZapretOptions(row model.Outbound, heldRestoreValidation bool) (model.Outbound, error) {
	return projectZapretRuntime(row, heldRestoreValidation, zapretRouteDefaults{}, nil)
}

// The installed broker admits the complete set in one operation. Projection
// reads the resulting grants; offline and hot reload do not receive them.
type ZapretBatchAdmitter func(zapretactivation.Validation) (ZapretStartupAdmission, error)

// A closed batch supplies stable addresses for the Core fence at cold start.
// It carries no live broker authorization or generation.
type ZapretStartupAdmission struct {
	Grants      []zapretactivation.Grant
	ClosedBatch *zapretactivation.BatchRequest
}

type zapretRuntimePath func(zapretactivation.Request) (string, error)

type ZapretAdmitter func(zapretactivation.Request) (zapretactivation.Grant, error)

func zapretRequest(row model.Outbound) (zapretactivation.Request, bool, error) {
	fields, binding, err := zapretOptions(row)
	if err != nil || binding == nil || !binding.Enabled {
		return zapretactivation.Request{}, false, err
	}
	request, err := zapretBoundRequest(row, fields, binding, zapretRouteDefaults{})
	return request, err == nil, err
}

type zapretRouteDefaults struct {
	mark                uint32
	bindInterface       string
	autoDetectInterface bool
}

func zapretBoundRequest(row model.Outbound, fields map[string]json.RawMessage, binding *hostoutbounds.ZapretBinding, defaults zapretRouteDefaults) (zapretactivation.Request, error) {
	if row.RemoteMissing {
		return zapretactivation.Request{}, fmt.Errorf("outbound %q: %w", binding.OutboundRef, ErrZapretPacketPathUnqualified)
	}
	dial, err := zapretDialBinding(fields, defaults)
	if err != nil {
		return zapretactivation.Request{}, fmt.Errorf("outbound %q: %w", binding.OutboundRef, err)
	}
	if dial.RoutingMark == 0 {
		dial.RoutingMark = defaults.mark
	}
	serialized, err := json.Marshal(row)
	if err != nil {
		return zapretactivation.Request{}, err
	}
	outer, err := zapretOuterSocket(row)
	if err != nil {
		return zapretactivation.Request{}, fmt.Errorf("outbound %q: %w", binding.OutboundRef, err)
	}
	return zapretactivation.Request{OutboundRef: binding.OutboundRef, OutboundRevision: fmt.Sprintf("%x", sha256.Sum256(serialized)),
		StrategyRef: binding.StrategyRef, Dial: dial, Outer: outer}, nil
}

func ZapretRequests(db *gorm.DB) ([]zapretactivation.Request, error) {
	var rows []*model.Outbound
	if err := db.Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	requests, _, err := zapretRequests(db, rows)
	return requests, err
}

func zapretRequests(db *gorm.DB, rows []*model.Outbound) ([]zapretactivation.Request, zapretRouteDefaults, error) {
	var requests []zapretactivation.Request
	var defaults zapretRouteDefaults
	for _, row := range rows {
		fields, binding, err := zapretOptions(*row)
		if err != nil {
			return nil, defaults, err
		}
		if binding == nil || !binding.Enabled {
			continue
		}
		if len(requests) == 0 {
			defaults, err = readZapretRouteDefaults(db)
			if err != nil {
				return nil, defaults, err
			}
		}
		request, err := zapretBoundRequest(*row, fields, binding, defaults)
		if err != nil {
			return nil, defaults, err
		}
		requests = append(requests, request)
	}
	return requests, defaults, nil
}

func readZapretRouteDefaults(db *gorm.DB) (zapretRouteDefaults, error) {
	var defaults zapretRouteDefaults
	var base model.Setting
	if err := db.Where("key = ?", "config").Limit(1).Find(&base).Error; err != nil {
		return defaults, err
	}
	if base.Key == "" {
		base.Value = baseconfig.DefaultBaseConfig
	}
	var config struct {
		Route map[string]json.RawMessage
	}
	if err := json.Unmarshal([]byte(base.Value), &config); err != nil {
		return defaults, err
	}
	projected, err := zapretcore.ReadRouteDefaults(config.Route)
	if err != nil {
		return defaults, err
	}
	return zapretRouteDefaults{mark: projected.Mark, bindInterface: projected.BindInterface, autoDetectInterface: projected.AutoDetectInterface}, nil
}

func admitZapretRows(db *gorm.DB, rows []*model.Outbound, admit ZapretBatchAdmitter) (zapretRuntimePath, zapretRouteDefaults, error) {
	requests, defaults, err := zapretRequests(db, rows)
	if err != nil || len(requests) == 0 {
		return nil, defaults, err
	}
	input, err := ZapretValidation(db, requests)
	if err != nil {
		return nil, defaults, err
	}
	admission, err := admit(input)
	if err != nil {
		refs := make([]string, len(requests))
		for i, request := range requests {
			refs[i] = fmt.Sprintf("outbound %q", request.OutboundRef)
		}
		return nil, defaults, fmt.Errorf("%s: %w", strings.Join(refs, ", "), err)
	}
	if closed := admission.ClosedBatch; closed != nil {
		if !closed.RequireManaged || !input.AllowsManagedLocalDirect() || !closed.AllowsManagedLocalDirect() || len(admission.Grants) != 0 || len(closed.Bindings) != len(requests) {
			return nil, defaults, ErrZapretPacketPathUnqualified
		}
		byRef := make(map[string]int, len(requests))
		for i, request := range requests {
			if !request.Equal(closed.Bindings[i]) || closed.ManagedEndpoint(i) == "" {
				return nil, defaults, ErrZapretPacketPathUnqualified
			}
			byRef[request.OutboundRef] = i
		}
		return func(request zapretactivation.Request) (string, error) {
			i, ok := byRef[request.OutboundRef]
			if !ok || !request.Equal(closed.Bindings[i]) {
				return "", ErrZapretPacketPathUnqualified
			}
			return zapretactivation.ManagedSocketPath(closed.ManagedEndpoint(i)), nil
		}, defaults, nil
	}
	grants := admission.Grants
	if len(grants) != len(requests) {
		return nil, defaults, ErrZapretPacketPathUnqualified
	}
	byRef := make(map[string]zapretactivation.Grant, len(requests))
	generations := make(map[string]bool, len(grants))
	for i, grant := range grants {
		if _, ok := grant.ProtectPath(requests[i]); !ok || generations[grant.Generation] {
			return nil, defaults, ErrZapretPacketPathUnqualified
		}
		if raw := input.Definitions[requests[i].StrategyRef]; raw != nil {
			var definition struct{ Revision string }
			if json.Unmarshal(raw, &definition) != nil || definition.Revision != grant.StrategyRevision {
				return nil, defaults, ErrZapretPacketPathUnqualified
			}
		}
		generations[grant.Generation] = true
		if _, exists := byRef[grant.OutboundRef]; exists {
			return nil, defaults, ErrZapretPacketPathUnqualified
		}
		byRef[grant.OutboundRef] = grant
	}
	return func(request zapretactivation.Request) (string, error) {
		path, ok := byRef[request.OutboundRef].ProtectPath(request)
		if !ok {
			return "", ErrZapretPacketPathUnqualified
		}
		return path, nil
	}, defaults, nil
}

func projectZapretRuntime(row model.Outbound, heldRestoreValidation bool, defaults zapretRouteDefaults, admit ZapretAdmitter) (model.Outbound, error) {
	var path zapretRuntimePath
	if admit != nil {
		path = func(request zapretactivation.Request) (string, error) {
			grant, err := admit(request)
			if err != nil {
				return "", err
			}
			path, ok := grant.ProtectPath(request)
			if !ok {
				return "", ErrZapretPacketPathUnqualified
			}
			return path, nil
		}
	}
	return projectZapretPath(row, heldRestoreValidation, defaults, path)
}

func projectZapretPath(row model.Outbound, heldRestoreValidation bool, defaults zapretRouteDefaults, admit zapretRuntimePath) (model.Outbound, error) {
	fields, binding, err := zapretOptions(row)
	if err != nil || binding == nil {
		return row, err
	}
	if binding.Enabled && !heldRestoreValidation {
		fail := func(cause error) (model.Outbound, error) {
			return model.Outbound{}, fmt.Errorf("outbound %q: %w", binding.OutboundRef, cause)
		}
		// Only a fresh socket in the normal namespace can enter the broker.
		if admit == nil {
			return fail(ErrZapretPacketPathUnqualified)
		}
		request, err := zapretBoundRequest(row, fields, binding, defaults)
		if err != nil {
			return model.Outbound{}, err
		}
		path, err := admit(request)
		if err != nil {
			return fail(err)
		}
		fields["protect_path"], _ = json.Marshal(path)
		if request.Dial.RoutingMark != 0 {
			// The exact grant carries this value. Let the broker set it with
			// the generation mark on the same unconnected descriptor.
			delete(fields, "routing_mark")
		}
	}
	delete(fields, zapretOption)
	row.Options, err = json.Marshal(fields)
	return row, err
}
