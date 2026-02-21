package delivery

import (
	"errors"
	"testing"
	"time"

	targetv1 "pubsub-router/proto/target/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestBackoff(t *testing.T) {
	cfg := RetryConfig{
		MaxAttempts:       5,
		InitialBackoffMs:  500,
		MaxBackoffMs:      30000,
		BackoffMultiplier: 2.0,
	}

	// Attempt 1 has no backoff (first attempt, no wait).
	if got := Backoff(1, cfg); got != 0 {
		t.Errorf("attempt 1: got %v, want 0", got)
	}

	// Attempt 2: initial = 500ms (before jitter).
	got2 := Backoff(2, cfg)
	if got2 < 400*time.Millisecond || got2 > 600*time.Millisecond {
		t.Errorf("attempt 2: got %v, want ~500ms ±10%%", got2)
	}

	// Attempt 3: initial * 2^1 = 1000ms.
	got3 := Backoff(3, cfg)
	if got3 < 800*time.Millisecond || got3 > 1200*time.Millisecond {
		t.Errorf("attempt 3: got %v, want ~1000ms ±10%%", got3)
	}

	// Attempt 4: initial * 2^2 = 2000ms.
	got4 := Backoff(4, cfg)
	if got4 < 1600*time.Millisecond || got4 > 2400*time.Millisecond {
		t.Errorf("attempt 4: got %v, want ~2000ms ±10%%", got4)
	}

	// High attempt: should be capped at maxBackoffMs.
	cfgLow := RetryConfig{
		MaxAttempts:       20,
		InitialBackoffMs:  500,
		MaxBackoffMs:      1000,
		BackoffMultiplier: 10.0,
	}
	got20 := Backoff(10, cfgLow)
	if got20 > 1200*time.Millisecond {
		t.Errorf("capped attempt: got %v, want <= 1200ms", got20)
	}
}

func TestIsRetryable(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		resp      *targetv1.EventResponse
		wantRetry bool
	}{
		{
			name:      "nil err and ack=true",
			err:       nil,
			resp:      &targetv1.EventResponse{Ack: true},
			wantRetry: false,
		},
		{
			name:      "nil err and ack=false (nack)",
			err:       nil,
			resp:      &targetv1.EventResponse{Ack: false},
			wantRetry: true,
		},
		{
			name:      "UNAVAILABLE is retryable",
			err:       status.Error(codes.Unavailable, "down"),
			wantRetry: true,
		},
		{
			name:      "DEADLINE_EXCEEDED is retryable",
			err:       status.Error(codes.DeadlineExceeded, "timeout"),
			wantRetry: true,
		},
		{
			name:      "INTERNAL is retryable",
			err:       status.Error(codes.Internal, "server error"),
			wantRetry: true,
		},
		{
			name:      "INVALID_ARGUMENT is terminal",
			err:       status.Error(codes.InvalidArgument, "bad request"),
			wantRetry: false,
		},
		{
			name:      "NOT_FOUND is terminal",
			err:       status.Error(codes.NotFound, "not found"),
			wantRetry: false,
		},
		{
			name:      "PERMISSION_DENIED is terminal",
			err:       status.Error(codes.PermissionDenied, "denied"),
			wantRetry: false,
		},
		{
			name:      "UNIMPLEMENTED is terminal",
			err:       status.Error(codes.Unimplemented, "not impl"),
			wantRetry: false,
		},
		{
			name:      "non-gRPC error is retryable",
			err:       errors.New("network error"),
			wantRetry: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsRetryable(tt.err, tt.resp)
			if got != tt.wantRetry {
				t.Errorf("IsRetryable() = %v, want %v", got, tt.wantRetry)
			}
		})
	}
}
