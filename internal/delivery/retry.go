package delivery

import (
	"math"
	"math/rand"
	"time"

	targetv1 "pubsub-router/proto/target/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RetryConfig holds retry policy parameters derived from a Subscription.
type RetryConfig struct {
	MaxAttempts       int
	InitialBackoffMs  int
	MaxBackoffMs      int
	BackoffMultiplier float64
}

// Backoff computes the wait duration before attempt number `attempt` (1-indexed).
// Formula: min(initial * multiplier^(attempt-1), max) ± 10% jitter.
func Backoff(attempt int, cfg RetryConfig) time.Duration {
	if attempt <= 1 {
		return 0
	}
	initial := float64(cfg.InitialBackoffMs)
	maxMs := float64(cfg.MaxBackoffMs)
	ms := initial * math.Pow(cfg.BackoffMultiplier, float64(attempt-2))
	if ms > maxMs {
		ms = maxMs
	}
	// ±10% jitter
	jitter := ms * 0.1 * (2*rand.Float64() - 1)
	ms += jitter
	if ms < 0 {
		ms = 0
	}
	return time.Duration(ms) * time.Millisecond
}

// IsRetryable returns true if the error or response should trigger a retry.
// Terminal gRPC codes return false. A nack (ack=false) is retryable.
func IsRetryable(err error, resp *targetv1.EventResponse) bool {
	if err != nil {
		st, ok := status.FromError(err)
		if !ok {
			// Non-gRPC error — treat as retryable (network-level failure).
			return true
		}
		switch st.Code() {
		case codes.Unavailable, codes.DeadlineExceeded, codes.Internal:
			return true
		case codes.InvalidArgument, codes.NotFound, codes.PermissionDenied, codes.Unimplemented:
			return false
		default:
			// Unknown codes: retry conservatively.
			return true
		}
	}
	// No error but nack.
	if resp != nil && !resp.Ack {
		return true
	}
	return false
}
