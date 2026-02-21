package fakereceiver

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	targetv1 "pubsub-router/proto/target/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// FailureMode controls how the receiver responds to gRPC calls.
type FailureMode string

const (
	ModeSuccess    FailureMode = "success"
	ModeFailFirstN FailureMode = "fail_first_n"
	ModeAlwaysFail FailureMode = "always_fail"
	ModeDelay      FailureMode = "delay"
)

// FailureConfig describes the current failure behavior.
type FailureConfig struct {
	Mode      FailureMode `json:"mode"`
	FailCount int         `json:"fail_count"`
	DelayMs   int         `json:"delay_ms"`
	FailCode  string      `json:"fail_code"`
}

// DefaultFailureConfig returns the default (success) config.
func DefaultFailureConfig() FailureConfig {
	return FailureConfig{
		Mode:     ModeSuccess,
		FailCode: "UNAVAILABLE",
	}
}

// ReceivedEvent records a single delivery attempt.
type ReceivedEvent struct {
	ID             string            `json:"id"`
	Type           string            `json:"type"`
	Source         string            `json:"source"`
	Subject        string            `json:"subject"`
	SubscriptionID string            `json:"subscription_id"`
	Attempt        int32             `json:"attempt"`
	ReceivedAt     time.Time         `json:"received_at"`
	Payload        []byte            `json:"payload"`
	ContentType    string            `json:"content_type"`
	Attributes     map[string]string `json:"attributes"`
}

// EventStore holds recorded events in memory.
type EventStore struct {
	mu     sync.RWMutex
	events []ReceivedEvent
}

// NewEventStore creates an empty event store.
func NewEventStore() *EventStore {
	return &EventStore{}
}

// Record adds an event to the store.
func (s *EventStore) Record(evt ReceivedEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, evt)
}

// All returns a copy of all recorded events.
func (s *EventStore) All() []ReceivedEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ReceivedEvent, len(s.events))
	copy(out, s.events)
	return out
}

// BySubscriptionID returns events filtered by subscription ID.
func (s *EventStore) BySubscriptionID(subID string) []ReceivedEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []ReceivedEvent
	for _, e := range s.events {
		if e.SubscriptionID == subID {
			out = append(out, e)
		}
	}
	return out
}

// Count returns the total number of recorded events.
func (s *EventStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.events)
}

// Reset clears all recorded events.
func (s *EventStore) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = nil
}

// Receiver implements the target.v1.EventReceiver gRPC service with failure modes.
type Receiver struct {
	targetv1.UnimplementedEventReceiverServer
	store *EventStore

	mu           sync.RWMutex
	config       FailureConfig
	requestCount atomic.Int64 // counts requests for fail_first_n mode
}

// NewReceiver creates a new Receiver backed by the given store with default (success) config.
func NewReceiver(store *EventStore) *Receiver {
	return &Receiver{
		store:  store,
		config: DefaultFailureConfig(),
	}
}

// SetConfig sets the failure configuration. Resets the request counter.
func (r *Receiver) SetConfig(cfg FailureConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.config = cfg
	r.requestCount.Store(0)
}

// GetConfig returns the current failure configuration.
func (r *Receiver) GetConfig() FailureConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.config
}

// ResetState clears events and resets the request counter.
func (r *Receiver) ResetState() {
	r.store.Reset()
	r.requestCount.Store(0)
}

// Store returns the underlying event store for inspection.
func (r *Receiver) Store() *EventStore {
	return r.store
}

// ReceiveEvent handles a delivery attempt. Records the event, then applies failure logic.
func (r *Receiver) ReceiveEvent(_ context.Context, req *targetv1.EventRequest) (*targetv1.EventResponse, error) {
	// Always record the event first, regardless of failure mode.
	evt := ReceivedEvent{
		ID:             req.GetId(),
		Type:           req.GetType(),
		Source:         req.GetSource(),
		Subject:        req.GetSubject(),
		SubscriptionID: req.GetSubscriptionId(),
		Attempt:        req.GetAttempt(),
		ReceivedAt:     time.Now().UTC(),
		Payload:        req.GetPayload(),
		ContentType:    req.GetContentType(),
		Attributes:     req.GetAttributes(),
	}
	r.store.Record(evt)

	// Apply failure logic.
	r.mu.RLock()
	cfg := r.config
	r.mu.RUnlock()

	switch cfg.Mode {
	case ModeAlwaysFail:
		return nil, status.Error(parseGRPCCode(cfg.FailCode), "always_fail mode")

	case ModeFailFirstN:
		n := r.requestCount.Add(1)
		if n <= int64(cfg.FailCount) {
			return nil, status.Error(parseGRPCCode(cfg.FailCode), "fail_first_n mode")
		}
		return &targetv1.EventResponse{Ack: true, Message: "ok"}, nil

	case ModeDelay:
		if cfg.DelayMs > 0 {
			time.Sleep(time.Duration(cfg.DelayMs) * time.Millisecond)
		}
		return &targetv1.EventResponse{Ack: true, Message: "ok (delayed)"}, nil

	default: // ModeSuccess
		return &targetv1.EventResponse{Ack: true, Message: "ok"}, nil
	}
}

// parseGRPCCode maps a string to a gRPC status code.
func parseGRPCCode(s string) codes.Code {
	switch s {
	case "INTERNAL":
		return codes.Internal
	case "DEADLINE_EXCEEDED":
		return codes.DeadlineExceeded
	default:
		return codes.Unavailable
	}
}
