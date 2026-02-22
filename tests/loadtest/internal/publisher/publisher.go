package publisher

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
	"pubsub-router/tests/loadtest/internal/generator"
)

// Config controls publisher behavior.
type Config struct {
	IngestURL   string        // base URL of the ingest service
	Rate        int           // events/sec
	Concurrency int           // number of goroutines, max 100
	Warmup      time.Duration // discard samples during warmup
}

// Stats tracks per-request results from a publisher run.
type Stats struct {
	Attempted int64
	Succeeded int64
	Failed    int64
	Latencies []time.Duration // client-side, only post-warmup
	Errors    []string
}

// Publisher sends events to the ingest service at a target rate.
type Publisher struct {
	cfg    Config
	client *http.Client
}

// NewPublisher creates a new Publisher with the given config.
func NewPublisher(cfg Config) *Publisher {
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 10
	}
	if cfg.Concurrency > 100 {
		cfg.Concurrency = 100
	}

	transport := &http.Transport{
		MaxIdleConnsPerHost: cfg.Concurrency,
	}

	return &Publisher{
		cfg: cfg,
		client: &http.Client{
			Transport: transport,
		},
	}
}

// Run publishes events at the configured rate for the given duration.
// It returns stats about the run.
func (p *Publisher) Run(ctx context.Context, factory *generator.EventFactory, duration time.Duration) Stats {
	// Burst of 1 ensures smooth rate limiting without initial token burst.
	limiter := rate.NewLimiter(rate.Limit(p.cfg.Rate), 1)

	ctx, cancel := context.WithTimeout(ctx, p.cfg.Warmup+duration)
	defer cancel()

	startTime := time.Now()
	warmupEnd := startTime.Add(p.cfg.Warmup)

	var (
		attempted int64
		succeeded int64
		failed    int64
		mu        sync.Mutex
		latencies []time.Duration
		errors    []string
		wg        sync.WaitGroup
	)

	topic := factory.Topic()
	url := fmt.Sprintf("%s/v1/events?topic=%s", p.cfg.IngestURL, topic)

	for i := 0; i < p.cfg.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				err := limiter.Wait(ctx)
				if err != nil {
					return // context cancelled or deadline exceeded
				}

				evt := factory.Generate()
				body, err := json.Marshal(evt)
				if err != nil {
					atomic.AddInt64(&attempted, 1)
					atomic.AddInt64(&failed, 1)
					mu.Lock()
					errors = append(errors, fmt.Sprintf("marshal: %v", err))
					mu.Unlock()
					continue
				}

				reqStart := time.Now()
				atomic.AddInt64(&attempted, 1)

				req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
				if err != nil {
					atomic.AddInt64(&failed, 1)
					mu.Lock()
					errors = append(errors, fmt.Sprintf("request: %v", err))
					mu.Unlock()
					continue
				}
				req.Header.Set("Content-Type", "application/json")

				resp, err := p.client.Do(req)
				latency := time.Since(reqStart)

				if err != nil {
					atomic.AddInt64(&failed, 1)
					mu.Lock()
					errors = append(errors, fmt.Sprintf("http: %v", err))
					mu.Unlock()
					continue
				}
				// Drain body to EOF before closing so the connection can be reused
				// by the HTTP keep-alive pool. Skipping this causes TIME_WAIT
				// accumulation and eventual ephemeral port exhaustion (EADDRNOTAVAIL).
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()

				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					atomic.AddInt64(&succeeded, 1)
				} else {
					atomic.AddInt64(&failed, 1)
					mu.Lock()
					errors = append(errors, fmt.Sprintf("status %d", resp.StatusCode))
					mu.Unlock()
				}

				if time.Now().After(warmupEnd) {
					mu.Lock()
					latencies = append(latencies, latency)
					mu.Unlock()
				}
			}
		}()
	}

	wg.Wait()
	return Stats{
		Attempted: atomic.LoadInt64(&attempted),
		Succeeded: atomic.LoadInt64(&succeeded),
		Failed:    atomic.LoadInt64(&failed),
		Latencies: latencies,
		Errors:    errors,
	}
}
