package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/AviaryDevs/solovey-backend/storage/model"
	"github.com/AviaryDevs/solovey-host/network/intent"
	corebox "github.com/AviaryDevs/solovey-runtime/core/box"
	"github.com/AviaryDevs/solovey-ui/componenthost/enabledstate"
	"github.com/AviaryDevs/solovey-ui/internal/entities/outbounds"
	broker "github.com/AviaryDevs/solovey-ui/internal/ops/privilegedbroker"
	"github.com/AviaryDevs/solovey-ui/internal/singbox/assembly"
	"github.com/AviaryDevs/solovey-ui/internal/zapretactivation"
	"gorm.io/gorm"
)

const zapretCatalogObject = "zapret-strategies"

type zapretBrokerCall func(context.Context, broker.Call, any) error

func invokePanelZapret(ctx context.Context, call broker.Call, response any) error {
	_, err := broker.NewClient(broker.RolePanel).Invoke(ctx, call, response)
	return err
}

func installedZapretAdmitter(ctx context.Context, ready, managedColdStart func() bool, invoke zapretBrokerCall, admitted *string, device **corebox.PreparedTUN, marks *corebox.PreparedRoutingMarks, recovery **managedZapretRecovery) outbounds.ZapretBatchAdmitter {
	return func(input zapretactivation.Validation) (outbounds.ZapretStartupAdmission, error) {
		var result outbounds.ZapretStartupAdmission
		if *admitted != "" {
			return result, outbounds.ErrZapretPacketPathUnqualified
		}
		closedAllowed := input.AllowsManagedLocalDirect() && managedColdStart != nil && managedColdStart()
		componentReady := ready()
		if !componentReady && !closedAllowed {
			return result, outbounds.ErrZapretPacketPathUnqualified
		}
		packed, err := zapretactivation.PackSelectedLists(input)
		if err != nil {
			return result, errors.Join(outbounds.ErrZapretPacketPathUnqualified, err)
		}
		var token [32]byte
		if _, err := rand.Read(token[:]); err != nil {
			return result, err
		}
		target := zapretactivation.BatchRequest{BatchID: hex.EncodeToString(token[:]), Validation: packed, RequireManaged: closedAllowed}
		var grant zapretactivation.BatchGrant
		if componentReady {
			// A published generation may exist even when no reply was received.
			*admitted = target.BatchID
			err = invoke(ctx, broker.Call{Verb: broker.VerbZapretAcquire, OperationID: "zapret-core-start", Payload: target, Timeout: 10 * time.Second}, &grant)
			if err != nil {
				err = handleZapretBrokerFailure(err, admitted)
			}
		} else {
			err = outbounds.ErrZapretPacketPathUnqualified
		}
		if err == nil {
			if grant.BatchID != target.BatchID || (input.TUN == nil) != (grant.TUN == nil) || len(grant.Bindings) != len(input.Bindings) {
				err = outbounds.ErrZapretPacketPathUnqualified
			} else {
				*recovery, err = newManagedZapretRecovery(target, grant)
			}
		}
		if err != nil {
			if !closedAllowed || ctx.Err() != nil {
				return result, errors.Join(outbounds.ErrZapretPacketPathUnqualified, err)
			}
			*recovery, err = newManagedZapretFence(target)
			if err != nil {
				return result, errors.Join(outbounds.ErrZapretPacketPathUnqualified, err)
			}
			result.ClosedBatch = &target
		} else {
			result.Grants = grant.Bindings
		}
		if grant.TUN != nil && result.ClosedBatch == nil {
			if *input.TUN != *grant.TUN {
				return result, outbounds.ErrZapretPacketPathUnqualified
			}
			*device = corebox.NewPreparedTUN(grant.TUN.Tag, zapretactivation.TUNInterface, func(start context.Context) (*os.File, error) {
				return broker.ReceiveZapretTUN(start, target.BatchID)
			})
		}
		for i, binding := range input.Bindings {
			if binding.Dial.RoutingMark == 0 {
				continue
			}
			var path string
			if result.ClosedBatch != nil {
				path = zapretactivation.ManagedSocketPath(target.ManagedEndpoint(i))
			} else {
				path, _ = grant.Bindings[i].ProtectPath(binding)
			}
			if path == "" {
				return result, outbounds.ErrZapretPacketPathUnqualified
			}
			if *marks == nil {
				*marks = make(corebox.PreparedRoutingMarks)
			}
			(*marks)[binding.OutboundRef] = path
		}
		return result, nil
	}
}

// The Core lifecycle lock also serializes the receipt. Keep it until the
// broker confirms retirement so an OFF save cannot report cleanup prematurely.
func (r *Runtime) retireZapretBatch() error {
	return r.retireZapretBatchWith(invokePanelZapret)
}

func (r *Runtime) retireZapretBatchWith(invoke zapretBrokerCall) error {
	var policy intent.ZapretFailurePolicy
	if recovery := r.zapretRecovery; recovery != nil {
		recovery.fence.Block()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := recovery.fence.Drain(ctx); err != nil {
			return fmt.Errorf("managed Zapret Direct is still draining: %w", err)
		}
		policy = intent.ZapretManagedLocalDirect
	}
	if r.zapretBatch == "" {
		r.zapretRecovery = nil
		return nil
	}
	err := invoke(context.Background(), broker.Call{Verb: broker.VerbZapretRelease, OperationID: "zapret-core-stop", Payload: zapretactivation.Retirement{BatchID: r.zapretBatch, Policy: policy}, Timeout: 5 * time.Second}, nil)
	if err != nil {
		return fmt.Errorf("could not confirm retirement of the Zapret generation: %w", err)
	}
	r.zapretBatch = ""
	r.zapretRecovery = nil
	return nil
}

func (s *ConfigService) validateCoreSaveCandidate(tx *gorm.DB, obj string, plan configSavePlan) error {
	if obj == zapretCatalogObject && !plan.RequiresCoreRestart() {
		// The catalog owner checks affected bindings before marking a rebind.
		// An inactive catalog edit neither launches nor replaces an engine.
		return nil
	}
	switch obj {
	case "inbounds", "outbounds", "endpoints", "services", "config", zapretCatalogObject:
		bound, err := outbounds.CheckZapretStartup(tx, true)
		if err != nil {
			return err
		}
		if bound || plan.RequiresCoreQuiescence() {
			ready := s.runtime().zapretComponentStarted()
			var setting model.Setting
			if err := tx.Where("key = ?", enabledstate.SettingKey("zapret")).Limit(1).Find(&setting).Error; err != nil {
				return err
			}
			if setting.Key != "" {
				enabled, err := strconv.ParseBool(setting.Value)
				ready = ready && err == nil && enabled
			}
			if err := assembly.ValidateCoreRestartFromDB(tx, ready); err != nil {
				return err
			}
			if bound {
				return validateInstalledZapret(tx)
			}
			return nil
		}
		if obj == "inbounds" {
			if err := assembly.ValidateUnboundZapretTUN(tx); err != nil {
				return err
			}
		}
	}
	return s.validateNativeInboundCandidate(tx)
}

func validateInstalledZapret(tx *gorm.DB) error {
	requests, err := outbounds.ZapretRequests(tx)
	if err != nil || len(requests) == 0 {
		return err
	}
	input, err := outbounds.ZapretValidation(tx, requests)
	if err != nil {
		return err
	}
	input.TUN, err = assembly.InstalledZapretTUNRequest(tx)
	if err != nil {
		return err
	}
	input, err = zapretactivation.PackSelectedLists(input)
	if err != nil {
		return errors.Join(outbounds.ErrZapretPacketPathUnqualified, err)
	}
	err = invokePanelZapret(tx.Statement.Context, broker.Call{Verb: broker.VerbZapretValidate, OperationID: "zapret-preflight",
		Payload: input, Timeout: 5 * time.Second}, nil)
	if err != nil {
		return handleZapretBrokerFailure(err, nil)
	}
	return nil
}

func handleZapretBrokerFailure(err error, pendingAcquire *string) error {
	var rejection *broker.PublicError
	if errors.As(err, &rejection) && rejection.Code == broker.CodeUnsupported {
		// The broker did not dispatch this request. Other errors may leave an
		// active grant or retained deny, so the caller must still retire them.
		if pendingAcquire != nil {
			*pendingAcquire = ""
		}
		err = broker.Failure(broker.CodeUnsupported, "this deployment has no Zapret packet-path adapter that can retain denial across broker and firewall restarts")
	}
	return errors.Join(outbounds.ErrZapretPacketPathUnqualified, err)
}

// ComponentHost cannot remove a dependency while an enabled outbound still
// owns it. Explicitly switching that binding OFF retires its grant first.
func validateZapretDisable(tx *gorm.DB, data json.RawMessage) error {
	settings, err := settingsDecodeSaveData(data)
	if err != nil {
		return err
	}
	value, present := settings[enabledstate.SettingKey("zapret")]
	if !present {
		return nil
	}
	enabled, err := strconv.ParseBool(value)
	if err != nil || enabled {
		return err
	}
	if _, err := outbounds.CheckZapretStartup(tx, false); err != nil {
		return fmt.Errorf("switch the Zapret binding OFF before disabling the component: %w", err)
	}
	return nil
}
