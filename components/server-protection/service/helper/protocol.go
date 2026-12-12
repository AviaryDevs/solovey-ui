// Package helper binds Server Protection's typed operations to the Panel broker and deployment.
package helper

import (
	"bytes"
	"io"

	binding "github.com/AviaryDevs/solovey-component-server-protection/binding/helper"
	canonical "github.com/AviaryDevs/solovey-component-server-protection/service/helpercontract"
)

const (
	ProtocolVersion       = canonical.ProtocolVersion
	HelperVersion         = canonical.HelperVersion
	HelperContractVersion = canonical.HelperContractVersion
	MaxRequestBytes       = canonical.MaxRequestBytes
	// An accepted candidate must always fit through a subsequent bounded live
	// observation. nft can add formatting and volatile counters to list output,
	// so acceptance is deliberately below the transport/artifact ceilings.
	MaxManagedCandidateBytes = canonical.MaxManagedCandidateBytes
	MaxOutputBytes           = canonical.MaxOutputBytes
	MaxArtifactBytes         = canonical.MaxArtifactBytes
)

type boundedBuffer struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedBuffer) Write(value []byte) (int, error) {
	original := len(value)
	remaining := b.limit - b.buffer.Len()
	if remaining <= 0 {
		b.truncated = b.truncated || original > 0
		return original, nil
	}
	if len(value) > remaining {
		value = value[:remaining]
		b.truncated = true
	}
	_, _ = b.buffer.Write(value)
	return original, nil
}

type Operation = canonical.Operation

const (
	OperationCapabilities         = canonical.OperationCapabilities
	OperationNFTValidate          = canonical.OperationNFTValidate
	OperationNFTObserve           = canonical.OperationNFTObserve
	OperationNFTApply             = canonical.OperationNFTApply
	OperationNFTRollback          = canonical.OperationNFTRollback
	OperationNginxDetectVersion   = canonical.OperationNginxDetectVersion
	OperationNginxValidate        = canonical.OperationNginxValidate
	OperationNginxInstall         = canonical.OperationNginxInstall
	OperationNginxSwitch          = canonical.OperationNginxSwitch
	OperationNginxReload          = canonical.OperationNginxReload
	OperationNginxVerify          = canonical.OperationNginxVerify
	OperationNginxRestore         = canonical.OperationNginxRestore
	OperationListenerOwnerObserve = canonical.OperationListenerOwnerObserve
	OperationSSHRecoveryObserve   = canonical.OperationSSHRecoveryObserve
)

type ErrorCode = canonical.ErrorCode

const (
	CodeInvalidRequest    = canonical.CodeInvalidRequest
	CodeUnsupported       = canonical.CodeUnsupported
	CodeMissingCapability = canonical.CodeMissingCapability
	CodePathForbidden     = canonical.CodePathForbidden
	CodeValidationFailed  = canonical.CodeValidationFailed
	CodeTimeout           = canonical.CodeTimeout
	CodeCanceled          = canonical.CodeCanceled
	CodeTransportFailed   = canonical.CodeTransportFailed
	CodeInternal          = canonical.CodeInternal
)

type Request = canonical.Request

type CapabilitiesRequest = canonical.CapabilitiesRequest

type NginxDetectVersionRequest = canonical.NginxDetectVersionRequest

type NginxValidateRequest = canonical.NginxValidateRequest

type BinaryIdentity = canonical.BinaryIdentity

type NginxInstallRequest = canonical.NginxInstallRequest

type NginxSwitchRequest = canonical.NginxSwitchRequest

type NginxReloadRequest = canonical.NginxReloadRequest

type NginxVerifyRequest = canonical.NginxVerifyRequest

type NginxRestoreRequest = canonical.NginxRestoreRequest

type NginxListener = canonical.NginxListener

type ListenerOwnerObserveRequest = canonical.ListenerOwnerObserveRequest

type SSHRecoveryObserveRequest = canonical.SSHRecoveryObserveRequest

type Capability = canonical.Capability

type CapabilitiesResult = canonical.CapabilitiesResult

type ListenerOwnerSupport = canonical.ListenerOwnerSupport

type ListenerOwnerObserveResult = canonical.ListenerOwnerObserveResult

type SSHRecoveryEvidenceKind = canonical.SSHRecoveryEvidenceKind

const (
	SSHRecoveryEvidenceJournald = canonical.SSHRecoveryEvidenceJournald
	SSHRecoveryEvidenceLogread  = canonical.SSHRecoveryEvidenceLogread
)

type SSHRecoverySupport = canonical.SSHRecoverySupport

type SSHRecoveryObservation = canonical.SSHRecoveryObservation

type SSHRecoveryResult = canonical.SSHRecoveryResult

type NginxVersionResult = canonical.NginxVersionResult

type NginxSupport = canonical.NginxSupport

type NginxResult = canonical.NginxResult

// NFTResult contains only integrity and managed-table facts. Raw nft output is
// deliberately never returned across the helper boundary.
type Response = canonical.Response

func DecodeRequest(reader io.Reader) (Request, error) { return canonical.DecodeRequest(reader) }

func ValidateRequest(r Request, root ManagedRoot) error { return binding.ValidateRequest(r, root) }
