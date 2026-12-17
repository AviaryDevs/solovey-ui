package privilegedbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"

	"github.com/AviaryDevs/solovey-platform/brokerstate"
	"github.com/AviaryDevs/solovey-platform/brokertransport"
)

type DialFunc func(context.Context, string) (net.Conn, error)

// ErrOutcomeUnconfirmed means the request may have reached the broker, but
// the client did not receive a usable reply. It does not authorize a retry.
var ErrOutcomeUnconfirmed = brokertransport.ErrOutcomeUnconfirmed

type Client struct {
	SocketPath string
	Role       Role
	Dial       DialFunc
	Verify     func(net.Conn, string) error
	Now        func() time.Time
	BootID     string
	sequence   atomic.Uint64
}

type Call struct {
	Verb           Verb
	OperationID    string
	IdempotencyKey string
	Fence          Fence
	Expected       Revisions
	Purpose        string
	RecoveryRef    string
	Timeout        time.Duration
	Payload        any
}

func NewClient(role Role) *Client {
	path := DefaultSocketPath
	if role == RoleSSHProof {
		path = ProofSocketPath
	}
	return &Client{SocketPath: path, Role: role, Now: time.Now}
}

func (c *Client) Invoke(ctx context.Context, call Call, target any) (*Receipt, error) {
	if ctx == nil {
		return nil, errors.New("broker request context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.Role != RolePanel && c.Role != RoleSSHProof {
		return nil, errors.New("broker client is not configured")
	}
	payload, payloadDigest, err := MarshalPayload(call.Payload)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if c.Now != nil {
		now = c.Now().UTC()
	}
	bootID := c.BootID
	if bootID == "" {
		bootID, err = currentBootID()
		if err != nil {
			return nil, errors.New("broker client boot identity is unavailable")
		}
	}
	timeout := call.Timeout
	if timeout <= 0 || timeout > 2*time.Minute {
		timeout = 15 * time.Second
	}
	requestID := fmt.Sprintf("req-%d-%d", now.UnixMilli(), c.sequence.Add(1))
	request := brokerstate.Request{ProtocolVersion: ProtocolVersion, CapabilityRevision: CapabilityRevision,
		BootID: bootID, Role: c.Role, Verb: call.Verb, RequestID: requestID, OperationID: call.OperationID,
		IdempotencyKey: call.IdempotencyKey, Fence: call.Fence, Expected: call.Expected,
		DeadlineAt: now.Add(timeout).UnixMilli(), Purpose: call.Purpose, RecoveryRef: call.RecoveryRef,
		PayloadDigest: payloadDigest, Payload: payload}
	strictJSON := call.Verb == VerbZapretValidate || call.Verb == VerbZapretAcquire
	exchange, err := brokertransport.PrepareClientExchange(request, strictJSON)
	if err != nil {
		if strictJSON {
			return nil, fmt.Errorf("selected Zapret bindings exceed or violate the broker request contract: %w", err)
		}
		return nil, fmt.Errorf("encode privileged broker request: %w", err)
	}
	dial := c.Dial
	if dial == nil {
		dialer := &net.Dialer{Timeout: minDuration(timeout, 5*time.Second)}
		dial = func(ctx context.Context, path string) (net.Conn, error) { return dialer.DialContext(ctx, "unix", path) }
	}
	verify := c.Verify
	if verify == nil && c.Dial == nil {
		verify = verifyServerConnection
	}
	var attest func(net.Conn) error
	if verify != nil {
		attest = func(connection net.Conn) error { return verify(connection, c.SocketPath) }
	}
	return exchange.Invoke(ctx, now.Add(timeout), func(ctx context.Context) (net.Conn, error) {
		return dial(ctx, c.SocketPath)
	}, attest, target)
}

func DecodeRawPayload(raw json.RawMessage, target any) error { return DecodePayload(raw, target) }

func minDuration(left, right time.Duration) time.Duration {
	if left < right {
		return left
	}
	return right
}
