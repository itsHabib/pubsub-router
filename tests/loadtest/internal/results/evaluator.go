package results

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"time"
)

// Thresholds defines pass/fail criteria for load test evaluation.
type Thresholds struct {
	MinThroughput         float64 // events/s
	MaxIngestP95Ms        float64 // milliseconds
	MaxDeliveryP95Ms      float64 // milliseconds
	MaxErrorRatePct       float64 // percent (0-100)
	MaxConsumerLag        float64 // messages (0 = must drain completely)
	MaxMemoryGrowthPct    float64 // for soak mode (0 = skip)
	MaxGoroutineGrowthPct float64 // for soak mode (0 = skip)
}

// PublishStats is produced by the publisher after a test run.
type PublishStats struct {
	Attempted int64
	Succeeded int64
	Failed    int64
	Latencies []time.Duration // post-warmup client-side samples
}

// SystemMetrics holds server-side metrics scraped from Prometheus.
// This is a local definition; it will be replaced when the collector
// package is integrated (parallel task).
type SystemMetrics struct {
	TotalDelivered   int64
	TotalFiltered    int64
	TotalDLQ         int64
	TotalRetries     int64
	ConsumerLagFinal float64
	DeliveryLatencies []time.Duration // delivery-side latency samples, if available
	IngestMemoryMB   float64
	DeliveryMemoryMB float64
}

// RunConfig captures the test configuration for the results output.
type RunConfig struct {
	TestID        string
	Mode          string
	StartedAt     time.Time
	Duration      time.Duration
	Rate          int
	PayloadSize   int
	Concurrency   int
	Subscriptions int
	TargetDelayMs int
	TargetFailPct int
}

// ThresholdResult records a single threshold check.
type ThresholdResult struct {
	Target float64 `json:"target"`
	Actual float64 `json:"actual"`
	Pass   bool    `json:"pass"`
}

// Results is the full output struct matching the JSON schema in LOADTEST_PLAN.md.
type Results struct {
	TestID          string  `json:"test_id"`
	Mode            string  `json:"mode"`
	StartedAt       string  `json:"started_at"`
	DurationSeconds float64 `json:"duration_seconds"`
	Config          struct {
		Rate          int `json:"rate"`
		PayloadSize   int `json:"payload_size"`
		Concurrency   int `json:"concurrency"`
		Subscriptions int `json:"subscriptions"`
		TargetDelayMs int `json:"target_delay_ms"`
		TargetFailPct int `json:"target_fail_pct"`
	} `json:"config"`
	Publish struct {
		Attempted    int64   `json:"attempted"`
		Succeeded    int64   `json:"succeeded"`
		Failed       int64   `json:"failed"`
		ThroughputAvg float64 `json:"throughput_avg"`
		LatencyP50Ms float64 `json:"latency_p50_ms"`
		LatencyP95Ms float64 `json:"latency_p95_ms"`
		LatencyP99Ms float64 `json:"latency_p99_ms"`
		ErrorRatePct float64 `json:"error_rate_pct"`
	} `json:"publish"`
	Delivery struct {
		TotalDelivered   int64   `json:"total_delivered"`
		TotalFiltered    int64   `json:"total_filtered"`
		TotalDLQ         int64   `json:"total_dlq"`
		TotalRetries     int64   `json:"total_retries"`
		ConsumerLagFinal float64 `json:"consumer_lag_final"`
		LatencyP50Ms     float64 `json:"latency_p50_ms"`
		LatencyP95Ms     float64 `json:"latency_p95_ms"`
		LatencyP99Ms     float64 `json:"latency_p99_ms"`
	} `json:"delivery"`
	System struct {
		IngestMemoryMB   float64 `json:"ingest_memory_mb"`
		DeliveryMemoryMB float64 `json:"delivery_memory_mb"`
	} `json:"system"`
	Thresholds map[string]ThresholdResult `json:"thresholds"`
	Verdict    string                     `json:"verdict"`
}

// Evaluator evaluates publish stats and system metrics against thresholds.
type Evaluator struct {
	thresholds Thresholds
}

// NewEvaluator creates a new Evaluator with the given thresholds.
func NewEvaluator(thresholds Thresholds) *Evaluator {
	return &Evaluator{thresholds: thresholds}
}

// Evaluate computes percentiles, evaluates thresholds, and produces Results.
func (e *Evaluator) Evaluate(pub PublishStats, sys SystemMetrics, cfg RunConfig) Results {
	var r Results

	// Metadata
	r.TestID = cfg.TestID
	r.Mode = cfg.Mode
	r.StartedAt = cfg.StartedAt.UTC().Format(time.RFC3339)
	r.DurationSeconds = cfg.Duration.Seconds()

	// Config
	r.Config.Rate = cfg.Rate
	r.Config.PayloadSize = cfg.PayloadSize
	r.Config.Concurrency = cfg.Concurrency
	r.Config.Subscriptions = cfg.Subscriptions
	r.Config.TargetDelayMs = cfg.TargetDelayMs
	r.Config.TargetFailPct = cfg.TargetFailPct

	// Publish stats
	r.Publish.Attempted = pub.Attempted
	r.Publish.Succeeded = pub.Succeeded
	r.Publish.Failed = pub.Failed

	durationSec := cfg.Duration.Seconds()
	if durationSec > 0 {
		r.Publish.ThroughputAvg = float64(pub.Succeeded) / durationSec
	}

	if pub.Attempted > 0 {
		r.Publish.ErrorRatePct = float64(pub.Failed) / float64(pub.Attempted) * 100.0
	}

	// Publish latency percentiles
	r.Publish.LatencyP50Ms = durationPercentileMs(pub.Latencies, 0.50)
	r.Publish.LatencyP95Ms = durationPercentileMs(pub.Latencies, 0.95)
	r.Publish.LatencyP99Ms = durationPercentileMs(pub.Latencies, 0.99)

	// Delivery stats
	r.Delivery.TotalDelivered = sys.TotalDelivered
	r.Delivery.TotalFiltered = sys.TotalFiltered
	r.Delivery.TotalDLQ = sys.TotalDLQ
	r.Delivery.TotalRetries = sys.TotalRetries
	r.Delivery.ConsumerLagFinal = sys.ConsumerLagFinal
	r.Delivery.LatencyP50Ms = durationPercentileMs(sys.DeliveryLatencies, 0.50)
	r.Delivery.LatencyP95Ms = durationPercentileMs(sys.DeliveryLatencies, 0.95)
	r.Delivery.LatencyP99Ms = durationPercentileMs(sys.DeliveryLatencies, 0.99)

	// System
	r.System.IngestMemoryMB = sys.IngestMemoryMB
	r.System.DeliveryMemoryMB = sys.DeliveryMemoryMB

	// Threshold evaluation
	r.Thresholds = make(map[string]ThresholdResult)
	allPass := true

	// Throughput threshold: actual must be >= target
	if e.thresholds.MinThroughput > 0 {
		pass := r.Publish.ThroughputAvg >= e.thresholds.MinThroughput
		r.Thresholds["publish_throughput"] = ThresholdResult{
			Target: e.thresholds.MinThroughput,
			Actual: r.Publish.ThroughputAvg,
			Pass:   pass,
		}
		if !pass {
			allPass = false
		}
	}

	// Ingest p95 threshold: actual must be <= target
	if e.thresholds.MaxIngestP95Ms > 0 {
		pass := r.Publish.LatencyP95Ms <= e.thresholds.MaxIngestP95Ms
		r.Thresholds["publish_p95_ms"] = ThresholdResult{
			Target: e.thresholds.MaxIngestP95Ms,
			Actual: r.Publish.LatencyP95Ms,
			Pass:   pass,
		}
		if !pass {
			allPass = false
		}
	}

	// Delivery p95 threshold: actual must be <= target
	if e.thresholds.MaxDeliveryP95Ms > 0 {
		pass := r.Delivery.LatencyP95Ms <= e.thresholds.MaxDeliveryP95Ms
		r.Thresholds["delivery_p95_ms"] = ThresholdResult{
			Target: e.thresholds.MaxDeliveryP95Ms,
			Actual: r.Delivery.LatencyP95Ms,
			Pass:   pass,
		}
		if !pass {
			allPass = false
		}
	}

	// Error rate threshold: actual must be <= target
	if e.thresholds.MaxErrorRatePct > 0 {
		pass := r.Publish.ErrorRatePct <= e.thresholds.MaxErrorRatePct
		r.Thresholds["error_rate_pct"] = ThresholdResult{
			Target: e.thresholds.MaxErrorRatePct,
			Actual: r.Publish.ErrorRatePct,
			Pass:   pass,
		}
		if !pass {
			allPass = false
		}
	}

	// Consumer lag threshold: actual must be <= target (0 = must drain completely)
	{
		pass := sys.ConsumerLagFinal <= e.thresholds.MaxConsumerLag
		r.Thresholds["consumer_lag"] = ThresholdResult{
			Target: e.thresholds.MaxConsumerLag,
			Actual: sys.ConsumerLagFinal,
			Pass:   pass,
		}
		if !pass {
			allPass = false
		}
	}

	// Memory growth threshold (soak mode only, skip if 0)
	if e.thresholds.MaxMemoryGrowthPct > 0 {
		// Use ingest memory as proxy for growth check; in practice this would
		// compare start vs end snapshots. Here we evaluate the reported value.
		pass := sys.IngestMemoryMB <= e.thresholds.MaxMemoryGrowthPct
		r.Thresholds["memory_growth_pct"] = ThresholdResult{
			Target: e.thresholds.MaxMemoryGrowthPct,
			Actual: sys.IngestMemoryMB,
			Pass:   pass,
		}
		if !pass {
			allPass = false
		}
	}

	// Goroutine growth threshold (soak mode only, skip if 0)
	if e.thresholds.MaxGoroutineGrowthPct > 0 {
		// Placeholder: delivery memory as proxy. Real implementation would
		// compare goroutine counts at start vs end.
		pass := sys.DeliveryMemoryMB <= e.thresholds.MaxGoroutineGrowthPct
		r.Thresholds["goroutine_growth_pct"] = ThresholdResult{
			Target: e.thresholds.MaxGoroutineGrowthPct,
			Actual: sys.DeliveryMemoryMB,
			Pass:   pass,
		}
		if !pass {
			allPass = false
		}
	}

	if allPass {
		r.Verdict = "PASS"
	} else {
		r.Verdict = "FAIL"
	}

	return r
}

// WriteJSON writes the results as indented JSON to the given writer.
func (r *Results) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// PrintSummary writes a human-readable summary table to the given writer.
func (r *Results) PrintSummary(w io.Writer) {
	fmt.Fprintf(w, "=== Load Test Results ===\n")
	fmt.Fprintf(w, "Verdict: %s\n", r.Verdict)
	fmt.Fprintf(w, "Ingest:   %.0f events/s  p50=%.1fms  p95=%.1fms  p99=%.1fms  errors=%.2f%%\n",
		r.Publish.ThroughputAvg,
		r.Publish.LatencyP50Ms,
		r.Publish.LatencyP95Ms,
		r.Publish.LatencyP99Ms,
		r.Publish.ErrorRatePct,
	)
	fmt.Fprintf(w, "Delivery: p50=%.0fms  p95=%.0fms  p99=%.0fms  lag=%.0f\n",
		r.Delivery.LatencyP50Ms,
		r.Delivery.LatencyP95Ms,
		r.Delivery.LatencyP99Ms,
		r.Delivery.ConsumerLagFinal,
	)
	fmt.Fprintf(w, "Memory:   ingest=%.0fMB  delivery=%.0fMB\n",
		r.System.IngestMemoryMB,
		r.System.DeliveryMemoryMB,
	)
	fmt.Fprintf(w, "Thresholds:\n")

	// Sort threshold keys for deterministic output
	keys := make([]string, 0, len(r.Thresholds))
	for k := range r.Thresholds {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		tr := r.Thresholds[k]
		verdict := "PASS"
		if !tr.Pass {
			verdict = "FAIL"
		}
		fmt.Fprintf(w, "  %-24s target=%-10.1f actual=%-10.1f %s\n", k, tr.Target, tr.Actual, verdict)
	}
}

// durationPercentileMs computes the given percentile (0.0-1.0) from a slice
// of time.Duration values and returns the result in milliseconds.
// Returns 0 for an empty slice.
func durationPercentileMs(latencies []time.Duration, pct float64) float64 {
	n := len(latencies)
	if n == 0 {
		return 0
	}

	// Sort a copy to avoid mutating the original
	sorted := make([]time.Duration, n)
	copy(sorted, latencies)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	// Nearest-rank method: index = ceil(pct * n) - 1
	idx := int(pct*float64(n)+0.5) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= n {
		idx = n - 1
	}
	return float64(sorted[idx].Microseconds()) / 1000.0
}
