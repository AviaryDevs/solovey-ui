package resources

import (
	"context"
	"time"

	canonical "github.com/AviaryDevs/solovey-host/componenthost/resources"
)

const (
	MaxResourceFacts                    = canonical.MaxResourceFacts
	MaxEndpointsPerResource             = canonical.MaxEndpointsPerResource
	MaxAdvertisedEndpointsPerResource   = canonical.MaxAdvertisedEndpointsPerResource
	MaxFrontingBackendProvidersV1       = canonical.MaxFrontingBackendProvidersV1
	MaxLocalProxyProvidersV1            = canonical.MaxLocalProxyProvidersV1
	MaxInboundTransportProvidersV2      = canonical.MaxInboundTransportProvidersV2
	MaxInterceptionProvidersV1          = canonical.MaxInterceptionProvidersV1
	DefaultTimeoutForFrontingProviderV1 = canonical.DefaultTimeoutForFrontingProviderV1
)

type (
	Registry                             = canonical.Registry
	FrontingBackendRegistryV1            = canonical.FrontingBackendRegistryV1
	LocalProxyRegistryV1                 = canonical.LocalProxyRegistryV1
	InboundTransportRegistryV2           = canonical.InboundTransportRegistryV2
	InterceptionRegistryV1               = canonical.InterceptionRegistryV1
	ForwardedIngressScopeRegistryV1      = canonical.ForwardedIngressScopeRegistryV1
	FrontingBackendProviderV1            = canonical.FrontingBackendProviderV1
	InboundTransportCapabilityProviderV2 = canonical.InboundTransportCapabilityProviderV2
)

var (
	Default                    = canonical.Default
	DefaultFrontingBackendsV1  = canonical.DefaultFrontingBackendsV1
	DefaultLocalProxiesV1      = canonical.DefaultLocalProxiesV1
	DefaultInboundTransportsV2 = canonical.DefaultInboundTransportsV2
	DefaultInterceptionsV1     = canonical.DefaultInterceptionsV1
	DefaultIngressScopesV1     = canonical.DefaultIngressScopesV1
)

func NewRegistry(cacheTTL time.Duration) *Registry {
	return canonical.NewRegistry(cacheTTL)
}

func NewFrontingBackendRegistryV1() *FrontingBackendRegistryV1 {
	return canonical.NewFrontingBackendRegistryV1()
}

func NewLocalProxyRegistryV1() *LocalProxyRegistryV1 {
	return canonical.NewLocalProxyRegistryV1()
}

func NewInboundTransportRegistryV2() *InboundTransportRegistryV2 {
	return canonical.NewInboundTransportRegistryV2()
}

func NewInterceptionRegistryV1() *InterceptionRegistryV1 {
	return canonical.NewInterceptionRegistryV1()
}

func NewForwardedIngressScopeRegistryV1() *ForwardedIngressScopeRegistryV1 {
	return canonical.NewForwardedIngressScopeRegistryV1()
}

func Register(contributor ResourceContributor) (func(), error) {
	return canonical.Register(contributor)
}

func RegisterFrontingBackendProviderV1(provider FrontingBackendProviderV1) (func(), error) {
	return canonical.RegisterFrontingBackendProviderV1(provider)
}

func RegisterLocalProxyProviderV1(provider LocalProxyProviderV1) (func(), error) {
	return canonical.RegisterLocalProxyProviderV1(provider)
}

func RegisterInboundTransportCapabilityProviderV2(provider InboundTransportCapabilityProviderV2) (func(), error) {
	return canonical.RegisterInboundTransportCapabilityProviderV2(provider)
}

func RegisterInterceptionProviderV1(provider InterceptionProviderV1) (func(), error) {
	return canonical.RegisterInterceptionProviderV1(provider)
}

func RegisterForwardedIngressScopeProviderV1(provider ForwardedIngressScopeProviderV1) (func(), error) {
	return canonical.RegisterForwardedIngressScopeProviderV1(provider)
}

func Snapshot(ctx context.Context) ResourceSnapshot {
	return canonical.Snapshot(ctx)
}

func Refresh(ctx context.Context) ResourceSnapshot {
	return canonical.Refresh(ctx)
}

func SnapshotExcluding(ctx context.Context, owners ...string) ResourceSnapshot {
	return canonical.SnapshotExcluding(ctx, owners...)
}
