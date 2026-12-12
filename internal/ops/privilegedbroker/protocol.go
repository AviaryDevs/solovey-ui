// Package privilegedbroker defines the only production panel-to-root
// authority boundary. The protocol contains typed semantic verbs; it has no
// command, argv, environment, arbitrary path, PID, or service-name escape
// hatch.
package privilegedbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/AviaryDevs/solovey-platform/brokerstate"
	"io"
	"time"
)

const (
	ProtocolVersion      = brokerstate.ProtocolVersion
	CapabilityRevision   = "broker-capabilities-1.3"
	MaxRequestBytes      = brokerstate.MaxRequestBytes
	MaxResponseBytes     = brokerstate.MaxResponseBytes
	MaxArtifactBytes     = brokerstate.MaxArtifactBytes
	MaxFrameBytes        = MaxRequestBytes
	DefaultSocketPath    = "/run/solovey-ui/privileged-broker.sock"
	ProofSocketPath      = "/run/solovey-ui/privileged-proof.sock"
	StandaloneSocketRoot = "/run/solovey-ui"
	RuntimeManifestPath  = StandaloneSocketRoot + "/broker-clients.json"
	DefaultManifest      = "/etc/solovey-ui/broker-clients.json"
	DefaultJournalRoot   = "/var/lib/solovey-ui-broker"
)

// TransportMode is a deployment-owned choice. It is intentionally closed:
// absence or failure of systemd activation never selects standalone mode.
type TransportMode string

const (
	SystemdActivated TransportMode = "SYSTEMD_ACTIVATED"
	StandaloneOwned  TransportMode = "STANDALONE_OWNED"
)

func (m TransportMode) Valid() bool { return m == SystemdActivated || m == StandaloneOwned }

type Role = brokerstate.Role

const (
	RolePanel    Role = "panel"
	RoleSSHProof Role = "ssh-proof"
)

type Verb = brokerstate.Verb

const (
	VerbCapabilities   Verb = "broker.capabilities.observe"
	VerbZapretAcquire  Verb = "zapret.path.acquire"
	VerbZapretRelease  Verb = "zapret.path.release"
	VerbZapretValidate Verb = "zapret.profile.validate"
	VerbZapretObserve  Verb = "zapret.path.observe"
	VerbZapretConfirm  Verb = "zapret.path.confirm"
	VerbHostBaseline   Verb = "host.baseline.observe"

	VerbSSHObserve      Verb = "ssh.posture.observe"
	VerbSSHPrepare      Verb = "ssh.policy.prepare"
	VerbSSHStage        Verb = "ssh.dropin.stage"
	VerbSSHRecoverStage Verb = "ssh.dropin.stage.recover"
	VerbSSHReleaseStage Verb = "ssh.dropin.stage.release"
	VerbSSHValidate     Verb = "ssh.dropin.validate"
	VerbSSHReload       Verb = "ssh.service.reload"
	VerbSSHArm          Verb = "ssh.reconnect.arm"
	VerbSSHRestore      Verb = "ssh.dropin.restore"
	VerbSSHInspect      Verb = "ssh.dropin.inspect"
	VerbSSHVerify       Verb = "ssh.reconnect.verify"
	VerbSSHProof        Verb = "ssh.reconnect.proof"

	VerbDeploymentObserve  Verb = "deployment.posture.observe"
	VerbDeploymentDoctor   Verb = "deployment.doctor.observe"
	VerbDeploymentPrepare  Verb = "deployment.migration.prepare"
	VerbDeploymentRelease  Verb = "deployment.checkpoint.release"
	VerbDeploymentApply    Verb = "deployment.migration.apply"
	VerbDeploymentVerify   Verb = "deployment.migration.verify"
	VerbDeploymentRollback Verb = "deployment.migration.rollback"

	VerbUpdateObserve  Verb = "update.release.observe"
	VerbUpdateStage    Verb = "update.artifact.stage"
	VerbUpdateRelease  Verb = "update.staging.release"
	VerbUpdatePrepare  Verb = "update.release.prepare"
	VerbUpdateActivate Verb = "update.release.activate"
	VerbUpdateVerify   Verb = "update.release.verify"
	VerbUpdateRollback Verb = "update.release.rollback"
)

type Fence = brokerstate.Fence
type Revisions = brokerstate.Revisions
type Request brokerstate.Request
type ErrorCode = brokerstate.ErrorCode
type Receipt = brokerstate.Receipt
type Response = brokerstate.Response

const (
	CodeInvalidRequest   = brokerstate.CodeInvalidRequest
	CodeUnauthorized     = brokerstate.CodeUnauthorized
	CodeUnsupported      = brokerstate.CodeUnsupported
	CodeCapability       = brokerstate.CodeCapability
	CodeDeadline         = brokerstate.CodeDeadline
	CodeIdempotency      = brokerstate.CodeIdempotency
	CodeFence            = brokerstate.CodeFence
	CodeRevision         = brokerstate.CodeRevision
	CodeRecoveryRequired = brokerstate.CodeRecoveryRequired
	CodeValidation       = brokerstate.CodeValidation
	CodeExecution        = brokerstate.CodeExecution
	CodeInternal         = brokerstate.CodeInternal
)

type PeerIdentity struct {
	PID                     int          `json:"pid"`
	UID                     uint32       `json:"uid"`
	GID                     uint32       `json:"gid"`
	Groups                  []uint32     `json:"groups,omitempty"`
	Executable              string       `json:"executable"`
	ExecutableDigest        string       `json:"executableDigest"`
	Device                  uint64       `json:"device"`
	Inode                   uint64       `json:"inode"`
	ExecutableSize          int64        `json:"executableSize"`
	ExecutableMode          uint32       `json:"executableMode"`
	ExecutableUID           uint32       `json:"executableUid"`
	ExecutableGID           uint32       `json:"executableGid"`
	StartTime               string       `json:"startTime"`
	CgroupUnit              string       `json:"cgroupUnit"`
	CgroupAvailability      string       `json:"cgroupAvailability"`
	CgroupPolicy            CgroupPolicy `json:"cgroupPolicy"`
	CgroupRevision          string       `json:"cgroupRevision"`
	CgroupAuthorityRevision string       `json:"cgroupAuthorityRevision"`
	SupervisorCgroup        string       `json:"supervisorCgroup,omitempty"`
	Supervisor              string       `json:"supervisor,omitempty"`
	ProcdService            string       `json:"procdService,omitempty"`
	ProcdInstance           string       `json:"procdInstance,omitempty"`
	SupervisorRelation      string       `json:"supervisorRelation,omitempty"`
	SupervisorPID           int          `json:"supervisorPid,omitempty"`
	SupervisorStart         string       `json:"supervisorStart,omitempty"`
	ManifestClient          string       `json:"manifestClient,omitempty"`
	CapabilitiesOnly        bool         `json:"capabilitiesOnly,omitempty"`
	BootID                  string       `json:"bootId"`
	ManifestRevision        string       `json:"manifestRevision"`
	Revision                string       `json:"revision"`
	//lint:ignore U1000 Linux pidfd attestation owns this platform-specific field.
	livenessFD int
	//lint:ignore U1000 Linux pidfd attestation owns this platform-specific field.
	hasLiveness bool
}

type WriterCredentials struct {
	PID int
	UID uint32
	GID uint32
}

type Handler func(context.Context, Request, PeerIdentity) (any, error)

type Definition struct {
	Role     Role
	Mutation bool
	// LocalPathAuthority is limited to the Zapret generation owner. It
	// serializes against broker mutations but uses broker-generated fences
	// because an expiring, live grant must never be replayed from a receipt.
	LocalPathAuthority         bool
	RetainResultUntilRelease   bool
	ReleasesRetainedResultVerb Verb
	Handler                    Handler
}

type Registry struct{ definitions map[Verb]Definition }

type HostBaselineObservation struct {
	Namespace uint64 `json:"namespace"`
}

func NewRegistry() *Registry { return &Registry{definitions: make(map[Verb]Definition)} }

func (r *Registry) Register(verb Verb, definition Definition) error {
	if r == nil || !validVerb(string(verb)) || definition.Handler == nil ||
		definition.Role != RolePanel && definition.Role != RoleSSHProof ||
		definition.LocalPathAuthority != (verb == VerbZapretValidate || verb == VerbZapretAcquire || verb == VerbZapretRelease || verb == VerbZapretObserve || verb == VerbZapretConfirm) ||
		definition.LocalPathAuthority && (definition.Role != RolePanel || definition.Mutation) ||
		(!definition.Mutation && (definition.RetainResultUntilRelease || definition.ReleasesRetainedResultVerb != "")) ||
		(definition.ReleasesRetainedResultVerb != "" && !validVerb(string(definition.ReleasesRetainedResultVerb))) {
		return errors.New("invalid broker handler definition")
	}
	if _, exists := r.definitions[verb]; exists {
		return fmt.Errorf("broker verb %q is already registered", verb)
	}
	r.definitions[verb] = definition
	return nil
}

func (r *Registry) definition(verb Verb) (Definition, bool) {
	if r == nil {
		return Definition{}, false
	}
	value, ok := r.definitions[verb]
	return value, ok
}

func (r *Registry) Verbs(role Role) []Verb {
	result := make([]Verb, 0, len(r.definitions))
	for verb, definition := range r.definitions {
		if definition.Role == role {
			result = append(result, verb)
		}
	}
	return result
}

type PublicError = brokerstate.PublicError

func Failure(code ErrorCode, safe string) error   { return brokerstate.Failure(code, safe) }
func publicFailure(err error) (ErrorCode, string) { return brokerstate.PublicFailure(err) }
func (r Request) Validate(now time.Time, definition Definition) error {
	return brokerstate.Request(r).Validate(now, CapabilityRevision, definition.Role, definition.Mutation)
}
func requestDigest(r Request) string   { return brokerstate.RequestDigest(brokerstate.Request(r)) }
func safeIdentifier(value string) bool { return brokerstate.ValidIdentifier(value) }
func validVerb(value string) bool      { return brokerstate.ValidVerb(value) }
func validDigest(value string) bool    { return brokerstate.ValidDigest(value) }
func Digest(value []byte) string       { return brokerstate.Digest(value) }
func MarshalPayload(value any) (json.RawMessage, string, error) {
	return brokerstate.MarshalPayload(value)
}
func DecodePayload(raw json.RawMessage, target any) error {
	return brokerstate.DecodePayload(raw, target)
}
func DecodeBoundedJSON(data []byte, target any, limit int64) error {
	return brokerstate.DecodeBoundedJSON(data, target, limit)
}
func WriteFrame(writer io.Writer, value any, limit int) error {
	return brokerstate.WriteFrame(writer, value, limit)
}
func ReadFrame(reader io.Reader, target any, limit int) error {
	return brokerstate.ReadFrame(reader, target, limit)
}
