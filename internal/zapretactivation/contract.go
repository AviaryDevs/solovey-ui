// Package zapretactivation defines the runtime-only projection returned by
// the authenticated broker. It contains no serialized sing-box options.
package zapretactivation

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"strings"

	"github.com/AviaryDevs/solovey-host/network/intent"
	"github.com/AviaryDevs/solovey-platform/network/routeevidence"
	"github.com/AviaryDevs/solovey-runtime/core/transportshape"
)

const (
	SocketRoot            = "/run/solovey-ui/zapret"
	CatalogKey            = "zapret.strategies"
	ManagedStrategyPrefix = "ui-zapret-"
	TUNInterface          = routeevidence.ZapretTUNName
)

// Keep operator-owned profile IDs and editable IDs in separate namespaces.
func ManagedStrategyRef(ref string) bool {
	return strings.HasPrefix(ref, ManagedStrategyPrefix)
}

type Request struct {
	OutboundRef      string      `json:"outboundRef"`
	OutboundRevision string      `json:"outboundRevision"`
	StrategyRef      string      `json:"strategyRef"`
	Dial             DialBinding `json:"dial,omitzero"`
	Outer            OuterSocket `json:"outer,omitzero"`
}

type OuterSocket = transportshape.OuterSocket
type OuterNetwork = transportshape.OuterNetwork
type DialBinding = transportshape.DialBinding

const (
	OuterTCP    = transportshape.OuterTCP
	OuterUDP    = transportshape.OuterUDP
	OuterTCPUDP = transportshape.OuterTCPUDP
)

type Grant struct {
	Request
	StrategyRevision string `json:"strategyRevision"`
	Generation       string `json:"generation"`
	ManagedEndpoint  string `json:"managedEndpoint,omitempty"`
}

// BatchID lets the Panel retire an ambiguous acquire (lost response) without
// retiring a different generation. A batch is private to one Core startup.
type BatchRequest struct {
	BatchID string `json:"batchId"`
	// RequireManaged preserves the runtime policy across broker restarts.
	RequireManaged bool `json:"requireManaged,omitempty"`
	// Recovery authorizes only the same logical binding and Strategy. The
	// broker still proves a fresh resource generation before publication.
	Recovery []ManagedBindingIdentity `json:"recovery,omitempty"`
	Validation
}

// A managed socket address identifies a binding, not a grant. Only the
// broker can authorize a peer or publish a generation at that address.
func (r BatchRequest) ManagedEndpoint(index int) string {
	if !ValidDigest(r.BatchID) || index < 0 || index >= len(r.Bindings) {
		return ""
	}
	var ordinal [8]byte
	binary.BigEndian.PutUint64(ordinal[:], uint64(index))
	key := append([]byte("solovey/managed-zapret/v1:"+r.BatchID), ordinal[:]...)
	key = append(key, r.Bindings[index].OutboundRevision...)
	digest := sha256.Sum256(key)
	return hex.EncodeToString(digest[:])
}

func ManagedSocketPath(endpoint string) string {
	if !ValidDigest(endpoint) {
		return ""
	}
	return SocketRoot + "/m-" + endpoint
}

type ManagedBindingIdentity struct {
	Endpoint         string `json:"endpoint"`
	StrategyRevision string `json:"strategyRevision"`
}

type BatchGrant struct {
	BatchID  string                     `json:"batchId"`
	Bindings []Grant                    `json:"bindings"`
	TUN      *TUNRequest                `json:"tun,omitempty"`
	Policy   intent.ZapretFailurePolicy `json:"failurePolicy,omitempty"`
}

type BatchIdentity struct {
	BatchID string `json:"batchId"`
}

// ManagedCommit identifies a prepared replacement. The broker checks the
// exact generation again before admitting any socket using its endpoint.
type ManagedCommit struct {
	BatchID    string `json:"batchId"`
	Generation string `json:"generation"`
}

type Retirement struct {
	BatchID string                     `json:"batchId"`
	Policy  intent.ZapretFailurePolicy `json:"failurePolicy,omitempty"`
}

type AppliedBinding struct {
	Request
	Generation       string         `json:"generation,omitempty"`
	StrategyRevision string         `json:"strategyRevision"`
	Queue            uint16         `json:"queue,omitempty"`
	NativeMatches    *NativeMatches `json:"nativeMatches,omitempty"`
}

// NativeMatches is scoped to an applied binding and its current engine, and
// says nothing about a packet verdict or the result of a native action.
type NativeMatches struct {
	Profiles []string `json:"profiles,omitempty"`
}

type Validation struct {
	Bindings    []Request                       `json:"bindings"`
	Definitions map[string]json.RawMessage      `json:"definitions,omitempty"`
	LuaSources  map[string]json.RawMessage      `json:"luaSources,omitempty"`
	DNS         map[string][]DNSPathRequirement `json:"dns,omitempty"`
	TUN         *TUNRequest                     `json:"tun,omitempty"`
	// The configuration owner found a consumer outside the local Direct scope.
	RequireStrict bool `json:"requireStrict,omitempty"`
}

func (v Validation) AllowsManagedLocalDirect() bool {
	if v.RequireStrict || v.TUN != nil || len(v.DNS) != 0 || len(v.Bindings) == 0 {
		return false
	}
	for _, binding := range v.Bindings {
		if !binding.Outer.IsZero() {
			return false
		}
	}
	return true
}

func LuaSourceKey(id, revision string) string { return id + "/" + revision }

// TUNRequest is the broker wire projection of an installed TUN candidate.
// The selected component validates it; a request alone grants no authority.
type TUNRequest struct {
	Tag     string       `json:"tag"`
	Address netip.Prefix `json:"address"`
	MTU     uint32       `json:"mtu"`
	Stack   string       `json:"stack,omitempty"`
}

func TUNSocketPath(batch string) (string, bool) {
	if !ValidDigest(batch) {
		return "", false
	}
	return SocketRoot + "/t-" + batch, true
}

type IPFamily = transportshape.IPFamily

const (
	FamilyFromProfile = transportshape.FamilyFromProfile
	FamilyIPv4        = transportshape.FamilyIPv4
	FamilyIPv6        = transportshape.FamilyIPv6

	DNSFamilyFromProfile = FamilyFromProfile
	DNSFamilyIPv4        = FamilyIPv4
	DNSFamilyIPv6        = FamilyIPv6
)

type DNSFamily = IPFamily

type DNSPathRequirement struct {
	Port         uint16    `json:"port"`
	Family       DNSFamily `json:"family,omitempty"`
	QUIC         bool      `json:"quic,omitempty"`
	PlainUDP     bool      `json:"plainUDP,omitempty"`     // UDP with same-detour TCP retry on truncation.
	DatagramOnly bool      `json:"datagramOnly,omitempty"` // UDP without QUIC or a TCP retry.
}

func (r Request) Equal(other Request) bool {
	return r.OutboundRef == other.OutboundRef && r.OutboundRevision == other.OutboundRevision &&
		r.StrategyRef == other.StrategyRef && r.Dial == other.Dial && r.Outer.Equal(other.Outer)
}

func (g Grant) ProtectPath(want Request) (string, bool) {
	if !g.Request.Equal(want) || !ValidDigest(want.OutboundRevision) || !ValidDigest(g.StrategyRevision) || !ValidDigest(g.Generation) {
		return "", false
	}
	if g.ManagedEndpoint != "" {
		if !want.Outer.IsZero() || !ValidDigest(g.ManagedEndpoint) {
			return "", false
		}
		return ManagedSocketPath(g.ManagedEndpoint), true
	}
	return SocketRoot + "/z-" + g.Generation, true
}

func ValidDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
