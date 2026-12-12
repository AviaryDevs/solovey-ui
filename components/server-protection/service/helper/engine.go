package helper

import (
	binding "github.com/AviaryDevs/solovey-component-server-protection/binding/helper"
	canonical "github.com/AviaryDevs/solovey-component-server-protection/service/helpercontract"
	sshbroker "github.com/AviaryDevs/solovey-ui/internal/ops/sshbroker"
)

type ContractEngine = binding.ContractEngine
type ListenerOwnerExecutor = binding.ListenerOwnerExecutor
type SSHRecoveryExecutor = binding.SSHRecoveryExecutor

// NewContractEngineWithSSHComposition accepts only the resolved release
// record produced by the SSH composition authority. Recovery never parses
// deployment environment selectors or caller-supplied targets.
func NewContractEngineWithSSHComposition(root ManagedRoot, composition sshbroker.ResolvedSSHComposition) ContractEngine {
	return binding.NewContractEngine(root, newComposedListenerOwnerExecutor(), newComposedSSHRecoveryExecutor(composition))
}

func SSHRecoveryCapabilityAvailable(value *CapabilitiesResult) bool {
	return canonical.SSHRecoveryCapabilityAvailable(value)
}
func DefaultCapabilities() *CapabilitiesResult        { return canonical.DefaultCapabilities() }
func setCapabilityRevision(value *CapabilitiesResult) { canonical.SetCapabilityRevision(value) }
func CapabilityAvailable(value *CapabilitiesResult, operation Operation) bool {
	return canonical.CapabilityAvailable(value, operation)
}
func ValidateCapabilities(value *CapabilitiesResult) error {
	return canonical.ValidateCapabilities(value)
}
