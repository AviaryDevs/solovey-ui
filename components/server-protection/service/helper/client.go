package helper

import (
	"time"

	binding "github.com/AviaryDevs/solovey-component-server-protection/binding/helper"
)

type LockValidator = binding.LockValidator
type InvocationFacts = binding.InvocationFacts
type Invoker = binding.Invoker
type ExecutionMetadata = binding.ExecutionMetadata
type AuditEvent = binding.AuditEvent
type AuditRecorder = binding.AuditRecorder
type Client = binding.Client

func NewClient(root ManagedRoot, locks LockValidator, invoker Invoker, audit AuditRecorder) (*Client, error) {
	return binding.NewClient(root, locks, invoker, audit)
}

func timeoutFor(operation Operation) time.Duration { return binding.TimeoutFor(operation) }
