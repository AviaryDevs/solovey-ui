package validation

import (
	"context"
	"github.com/AviaryDevs/solovey-runtime/config/compatibility"

	"github.com/AviaryDevs/solovey-runtime/config/diagnostics"
	"github.com/AviaryDevs/solovey-runtime/config/rules"
	corebox "github.com/AviaryDevs/solovey-runtime/core/box"
	corelogging "github.com/AviaryDevs/solovey-runtime/core/logging"
	"github.com/AviaryDevs/solovey-runtime/core/registry"
	entityinbounds "github.com/AviaryDevs/solovey-ui/internal/entities/inbounds"
	entityprotocol "github.com/AviaryDevs/solovey-ui/internal/entities/protocol"
	"github.com/AviaryDevs/solovey-ui/internal/entities/ssmcache"
	entitytls "github.com/AviaryDevs/solovey-ui/internal/entities/tls"
	singboxconfig "github.com/AviaryDevs/solovey-ui/internal/singbox/config"
	"github.com/sagernet/sing-box/option"
)

type DryChecker struct{}

func NewDryChecker() DryChecker {
	return DryChecker{}
}

func (DryChecker) ValidateConfig(sbConfig []byte) error {
	ctx, opt, err := decodeConfig(sbConfig)
	if err != nil {
		return err
	}
	instance, err := corebox.NewBox(corebox.Options{Context: corelogging.WithDryValidation(ctx), Options: opt})
	if err != nil {
		return err
	}
	return instance.Close()
}

// ValidateConfigShape uses the same owner checks and pinned decoder without
// constructing transports or reading local rule-set/certificate files. Draft
// previews use it before the asset owner prepares the complete apply candidate.
func (DryChecker) ValidateConfigShape(sbConfig []byte) error {
	_, _, err := decodeConfig(sbConfig)
	return err
}

func decodeConfig(sbConfig []byte) (context.Context, option.Options, error) {
	ctx := registry.Context(registry.WithSSMCacheRoot(context.Background(), ssmcache.Root()))
	var opt option.Options
	if err := diagnostics.FirstError(OwnerOptionsFindings(sbConfig)); err != nil {
		return ctx, opt, err
	}
	if err := diagnostics.FirstError(entitytls.CertificateConfigFindings(sbConfig)); err != nil {
		return ctx, opt, err
	}
	if err := diagnostics.FirstError(entitytls.TLSConfigFindings(sbConfig)); err != nil {
		return ctx, opt, err
	}
	if err := diagnostics.FirstError(entityprotocol.ConfigFindings(sbConfig)); err != nil {
		return ctx, opt, err
	}
	if _, err := rules.ValidateRuleConditions(sbConfig); err != nil {
		return ctx, opt, err
	}
	if _, err := compatibility.ValidateDNSConfig(sbConfig); err != nil {
		return ctx, opt, err
	}
	if err := diagnostics.FirstError(singboxconfig.CurrentDNSRuntimeFindings(sbConfig)); err != nil {
		return ctx, opt, err
	}
	if _, err := singboxconfig.ValidateHTTPConfig(sbConfig); err != nil {
		return ctx, opt, err
	}
	if err := diagnostics.FirstError(entityinbounds.TUNDNSFindings(sbConfig)); err != nil {
		return ctx, opt, err
	}
	if err := opt.UnmarshalJSONContext(ctx, sbConfig); err != nil {
		return ctx, opt, err
	}
	return ctx, opt, nil
}
