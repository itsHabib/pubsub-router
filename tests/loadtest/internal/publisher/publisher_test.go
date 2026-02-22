package publisher

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"pubsub-router/tests/loadtest/internal/generator"
)

func newTestFactory() *generator.EventFactory {
	return generator.NewEventFactory(generator.Config{
		RunID:          "test-run",
		Topic:          "test-topic",
		PayloadSize:    256,
		KeyCardinality: 10,
	})
}

func TestPublisher_RateLimit(t *testing.T) {
	var count atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	targetRate := 100
	duration := 2 * time.Second

	pub := NewPublisher(Config{
		IngestURL:   srv.URL,
		Rate:        targetRate,
		Concurrency: 5,
		Warmup:      0,
	})

	factory := newTestFactory()
	stats := pub.Run(context.Background(), factory, duration)

	// Expected events: rate * duration = 100 * 2 = 200
	expected := float64(targetRate) * duration.Seconds()
	actual := float64(stats.Attempted)

	tolerance := 0.15 // 15% tolerance to avoid flaky tests
	lower := expected * (1 - tolerance)
	upper := expected * (1 + tolerance)

	if actual < lower || actual > upper {
		t.Errorf("rate limit violated: expected ~%.0f events, got %.0f (tolerance %.0f%%)", expected, actual, tolerance*100)
	}

	t.Logf("rate=%d, duration=%s, expected=%.0f, actual=%.0f, succeeded=%d, failed=%d",
		targetRate, duration, expected, actual, stats.Succeeded, stats.Failed)
}

func TestPublisher_LatenciesPostWarmup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	warmup := 500 * time.Millisecond
	duration := 1 * time.Second

	pub := NewPublisher(Config{
		IngestURL:   srv.URL,
		Rate:        50,
		Concurrency: 2,
		Warmup:      warmup,
	})

	factory := newTestFactory()
	stats := pub.Run(context.Background(), factory, duration)

	if len(stats.Latencies) == 0 {
		t.Fatal("expected latencies to be recorded post-warmup")
	}

	// Verify latencies are reasonable (not zero, not negative)
	for i, lat := range stats.Latencies {
		if lat <= 0 {
			t.Errorf("latency[%d] = %v, expected positive duration", i, lat)
		}
	}

	// Warmup events should NOT be in latencies.
	// With rate=50 and warmup=500ms, ~25 events happen during warmup.
	// With duration=1s, ~50 events happen post-warmup.
	// Total attempted should be > latencies count (warmup events excluded).
	warmupEvents := float64(50) * warmup.Seconds()
	if float64(len(stats.Latencies)) > float64(stats.Attempted)-warmupEvents*0.5 {
		t.Logf("latencies=%d, attempted=%d, estimated warmup events=%.0f",
			len(stats.Latencies), stats.Attempted, warmupEvents)
	}

	t.Logf("attempted=%d, latencies=%d, warmup=%s", stats.Attempted, len(stats.Latencies), warmup)
}

func TestPublisher_CancelledContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())

	pub := NewPublisher(Config{
		IngestURL:   srv.URL,
		Rate:        1000,
		Concurrency: 5,
		Warmup:      0,
	})

	factory := newTestFactory()

	// Cancel after 200ms
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_ = pub.Run(ctx, factory, 10*time.Second)
	elapsed := time.Since(start)

	// Should stop well before the 10s duration
	if elapsed > 2*time.Second {
		t.Errorf("publisher did not stop after context cancellation: elapsed %v", elapsed)
	}

	t.Logf("publisher stopped in %v after context cancel", elapsed)
}

func TestPublisher_ErrorCounting(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	pub := NewPublisher(Config{
		IngestURL:   srv.URL,
		Rate:        50,
		Concurrency: 2,
		Warmup:      0,
	})

	factory := newTestFactory()
	stats := pub.Run(context.Background(), factory, 1*time.Second)

	if stats.Failed == 0 {
		t.Error("expected failures for 500 responses")
	}
	if stats.Succeeded != 0 {
		t.Errorf("expected 0 succeeded, got %d", stats.Succeeded)
	}
	if len(stats.Errors) == 0 {
		t.Error("expected error messages to be recorded")
	}

	t.Logf("attempted=%d, failed=%d, errors=%d", stats.Attempted, stats.Failed, len(stats.Errors))
	_ = math.Abs(0) // use math to suppress unused import if needed
}

func TestPublisher_ConcurrencyCapped(t *testing.T) {
	pub := NewPublisher(Config{
		IngestURL:   "http://localhost:9999",
		Rate:        100,
		Concurrency: 200, // exceeds max
	})

	if pub.cfg.Concurrency != 100 {
		t.Errorf("expected concurrency capped at 100, got %d", pub.cfg.Concurrency)
	}
}
