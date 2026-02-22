package results

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// makeLatencies creates a sorted slice of durations from 1ms to n*ms.
func makeLatencies(n int) []time.Duration {
	latencies := make([]time.Duration, n)
	for i := 0; i < n; i++ {
		latencies[i] = time.Duration(i+1) * time.Millisecond
	}
	return latencies
}

func TestPercentileCalculation(t *testing.T) {
	// 100 samples: 1ms, 2ms, ..., 100ms
	latencies := makeLatencies(100)

	tests := []struct {
		name     string
		pct      float64
		wantMs   float64
	}{
		{"p50", 0.50, 50.0},
		{"p95", 0.95, 95.0},
		{"p99", 0.99, 99.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := durationPercentileMs(latencies, tt.pct)
			if got != tt.wantMs {
				t.Errorf("durationPercentileMs(%s): got %.1fms, want %.1fms", tt.name, got, tt.wantMs)
			}
		})
	}
}

func TestPercentileEmptySlice(t *testing.T) {
	got := durationPercentileMs(nil, 0.95)
	if got != 0 {
		t.Errorf("expected 0 for empty slice, got %f", got)
	}
}

func TestPercentileSingleElement(t *testing.T) {
	latencies := []time.Duration{5 * time.Millisecond}
	got := durationPercentileMs(latencies, 0.99)
	if got != 5.0 {
		t.Errorf("expected 5.0ms, got %.1fms", got)
	}
}

func TestPercentileDoesNotMutateInput(t *testing.T) {
	// Provide unsorted input
	latencies := []time.Duration{
		10 * time.Millisecond,
		1 * time.Millisecond,
		5 * time.Millisecond,
	}
	original := make([]time.Duration, len(latencies))
	copy(original, latencies)

	durationPercentileMs(latencies, 0.50)

	for i, v := range latencies {
		if v != original[i] {
			t.Fatalf("input slice was mutated at index %d: got %v, want %v", i, v, original[i])
		}
	}
}

func TestThresholdAllPass(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MinThroughput:    5000,
		MaxIngestP95Ms:   20,
		MaxDeliveryP95Ms: 50,
		MaxErrorRatePct:  1.0,
		MaxConsumerLag:   0,
	})

	pub := PublishStats{
		Attempted: 300100,
		Succeeded: 300100,
		Failed:    0,
		Latencies: make([]time.Duration, 100),
	}
	// Latencies from 0 to 19.8ms: p95 should be well under 20ms
	for i := 0; i < 100; i++ {
		pub.Latencies[i] = time.Duration(i*200) * time.Microsecond
	}

	sys := SystemMetrics{
		TotalDelivered:    300100,
		ConsumerLagFinal:  0,
		DeliveryLatencies: make([]time.Duration, 100),
		IngestMemoryMB:    85,
		DeliveryMemoryMB:  120,
	}
	for i := 0; i < 100; i++ {
		sys.DeliveryLatencies[i] = time.Duration(i*500) * time.Microsecond // p95 ~ 47ms < 50ms
	}

	cfg := RunConfig{
		TestID:    "test-001",
		Mode:      "e2e",
		StartedAt: time.Date(2026, 2, 21, 12, 0, 0, 0, time.UTC),
		Duration:  60 * time.Second, // 300100/60 = 5001.7 events/s >= 5000
		Rate:      5000,
	}

	r := eval.Evaluate(pub, sys, cfg)

	if r.Verdict != "PASS" {
		t.Errorf("expected PASS verdict, got %s", r.Verdict)
		for k, tr := range r.Thresholds {
			if !tr.Pass {
				t.Logf("  FAIL: %s target=%.1f actual=%.1f", k, tr.Target, tr.Actual)
			}
		}
	}

	// Verify all thresholds are present and pass
	expectedThresholds := []string{
		"publish_throughput", "publish_p95_ms", "delivery_p95_ms",
		"error_rate_pct", "consumer_lag",
	}
	for _, name := range expectedThresholds {
		tr, ok := r.Thresholds[name]
		if !ok {
			t.Errorf("threshold %q not found in results", name)
			continue
		}
		if !tr.Pass {
			t.Errorf("threshold %q should pass: target=%.1f actual=%.1f", name, tr.Target, tr.Actual)
		}
	}
}

func TestThresholdThroughputFail(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MinThroughput: 10000,
	})
	pub := PublishStats{
		Attempted: 50000,
		Succeeded: 50000,
		Latencies: makeLatencies(10),
	}
	cfg := RunConfig{
		Duration: 60 * time.Second,
	}

	r := eval.Evaluate(pub, SystemMetrics{}, cfg)

	if r.Verdict != "FAIL" {
		t.Errorf("expected FAIL verdict, got %s", r.Verdict)
	}
	tr := r.Thresholds["publish_throughput"]
	if tr.Pass {
		t.Errorf("throughput should fail: target=%.1f actual=%.1f", tr.Target, tr.Actual)
	}
}

func TestThresholdLatencyFail(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MaxIngestP95Ms: 10, // 10ms max
	})

	// Latencies from 1ms to 100ms, p95 = 95ms >> 10ms threshold
	pub := PublishStats{
		Attempted: 100,
		Succeeded: 100,
		Latencies: makeLatencies(100),
	}
	cfg := RunConfig{
		Duration: 10 * time.Second,
	}

	r := eval.Evaluate(pub, SystemMetrics{}, cfg)

	if r.Verdict != "FAIL" {
		t.Errorf("expected FAIL verdict, got %s", r.Verdict)
	}
	tr := r.Thresholds["publish_p95_ms"]
	if tr.Pass {
		t.Errorf("latency should fail: target=%.1f actual=%.1f", tr.Target, tr.Actual)
	}
}

func TestThresholdErrorRateFail(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MaxErrorRatePct: 1.0,
	})
	pub := PublishStats{
		Attempted: 1000,
		Succeeded: 900,
		Failed:    100, // 10% error rate
		Latencies: makeLatencies(10),
	}
	cfg := RunConfig{
		Duration: 10 * time.Second,
	}

	r := eval.Evaluate(pub, SystemMetrics{}, cfg)

	if r.Verdict != "FAIL" {
		t.Errorf("expected FAIL verdict, got %s", r.Verdict)
	}
	tr := r.Thresholds["error_rate_pct"]
	if tr.Pass {
		t.Errorf("error rate should fail: target=%.1f actual=%.1f", tr.Target, tr.Actual)
	}
}

func TestThresholdConsumerLagFail(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MaxConsumerLag: 0,
	})
	sys := SystemMetrics{
		ConsumerLagFinal: 500,
	}
	cfg := RunConfig{
		Duration: 10 * time.Second,
	}

	r := eval.Evaluate(PublishStats{}, sys, cfg)

	if r.Verdict != "FAIL" {
		t.Errorf("expected FAIL verdict, got %s", r.Verdict)
	}
	tr := r.Thresholds["consumer_lag"]
	if tr.Pass {
		t.Errorf("consumer lag should fail: target=%.1f actual=%.1f", tr.Target, tr.Actual)
	}
}

func TestThresholdDeliveryP95Fail(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MaxDeliveryP95Ms: 20,
	})
	sys := SystemMetrics{
		DeliveryLatencies: makeLatencies(100), // p95 = 95ms >> 20ms
	}
	cfg := RunConfig{
		Duration: 10 * time.Second,
	}

	r := eval.Evaluate(PublishStats{}, sys, cfg)

	if r.Verdict != "FAIL" {
		t.Errorf("expected FAIL verdict, got %s", r.Verdict)
	}
	tr := r.Thresholds["delivery_p95_ms"]
	if tr.Pass {
		t.Errorf("delivery p95 should fail: target=%.1f actual=%.1f", tr.Target, tr.Actual)
	}
}

func TestVerdictPassOnlyWhenAllPass(t *testing.T) {
	// One threshold passes, one fails -- verdict must be FAIL
	eval := NewEvaluator(Thresholds{
		MinThroughput:  100,
		MaxIngestP95Ms: 1, // very tight: 1ms max
	})
	pub := PublishStats{
		Attempted: 10000,
		Succeeded: 10000,
		Latencies: makeLatencies(100), // p95 = 95ms >> 1ms
	}
	cfg := RunConfig{
		Duration: 10 * time.Second,
	}

	r := eval.Evaluate(pub, SystemMetrics{}, cfg)

	if r.Verdict != "FAIL" {
		t.Errorf("expected FAIL when any threshold fails, got %s", r.Verdict)
	}

	// Verify mixed results
	if !r.Thresholds["publish_throughput"].Pass {
		t.Error("throughput threshold should pass")
	}
	if r.Thresholds["publish_p95_ms"].Pass {
		t.Error("latency threshold should fail")
	}
}

func TestJSONOutputValid(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MinThroughput:  5000,
		MaxIngestP95Ms: 20,
		MaxErrorRatePct: 1.0,
	})
	pub := PublishStats{
		Attempted: 300000,
		Succeeded: 299850,
		Failed:    150,
		Latencies: makeLatencies(100),
	}
	sys := SystemMetrics{
		TotalDelivered:   299850,
		IngestMemoryMB:   85,
		DeliveryMemoryMB: 120,
	}
	cfg := RunConfig{
		TestID:        "test-json-001",
		Mode:          "publish-only",
		StartedAt:     time.Date(2026, 2, 21, 12, 0, 0, 0, time.UTC),
		Duration:      60 * time.Second,
		Rate:          5000,
		PayloadSize:   1024,
		Concurrency:   10,
		Subscriptions: 1,
	}

	r := eval.Evaluate(pub, sys, cfg)

	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatalf("WriteJSON failed: %v", err)
	}

	jsonStr := buf.String()
	if jsonStr == "" {
		t.Fatal("WriteJSON produced empty output")
	}

	// Verify it's valid JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("JSON output is not valid: %v\nOutput:\n%s", err, jsonStr)
	}

	// Verify expected top-level fields
	expectedFields := []string{
		"test_id", "mode", "started_at", "duration_seconds",
		"config", "publish", "delivery", "system", "thresholds", "verdict",
	}
	for _, field := range expectedFields {
		if _, ok := parsed[field]; !ok {
			t.Errorf("JSON output missing field %q", field)
		}
	}

	// Verify specific values
	if parsed["test_id"] != "test-json-001" {
		t.Errorf("test_id: got %v, want test-json-001", parsed["test_id"])
	}
	if parsed["mode"] != "publish-only" {
		t.Errorf("mode: got %v, want publish-only", parsed["mode"])
	}
	if parsed["verdict"] != "FAIL" && parsed["verdict"] != "PASS" {
		t.Errorf("verdict should be PASS or FAIL, got %v", parsed["verdict"])
	}

	// Verify publish sub-fields
	pub2, ok := parsed["publish"].(map[string]interface{})
	if !ok {
		t.Fatal("publish field is not an object")
	}
	pubFields := []string{
		"attempted", "succeeded", "failed", "throughput_avg",
		"latency_p50_ms", "latency_p95_ms", "latency_p99_ms", "error_rate_pct",
	}
	for _, f := range pubFields {
		if _, ok := pub2[f]; !ok {
			t.Errorf("publish missing field %q", f)
		}
	}

	// Verify config sub-fields
	cfg2, ok := parsed["config"].(map[string]interface{})
	if !ok {
		t.Fatal("config field is not an object")
	}
	cfgFields := []string{
		"rate", "payload_size", "concurrency", "subscriptions",
		"target_delay_ms", "target_fail_pct",
	}
	for _, f := range cfgFields {
		if _, ok := cfg2[f]; !ok {
			t.Errorf("config missing field %q", f)
		}
	}
}

func TestPrintSummaryProducesOutput(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MinThroughput:  5000,
		MaxIngestP95Ms: 20,
		MaxErrorRatePct: 1.0,
	})
	pub := PublishStats{
		Attempted: 300000,
		Succeeded: 299850,
		Failed:    150,
		Latencies: makeLatencies(100),
	}
	sys := SystemMetrics{
		TotalDelivered:   299850,
		IngestMemoryMB:   85,
		DeliveryMemoryMB: 120,
	}
	cfg := RunConfig{
		TestID:   "test-summary",
		Mode:     "e2e",
		Duration: 60 * time.Second,
		Rate:     5000,
	}

	r := eval.Evaluate(pub, sys, cfg)

	var buf bytes.Buffer
	r.PrintSummary(&buf)

	output := buf.String()
	if output == "" {
		t.Fatal("PrintSummary produced empty output")
	}

	// Verify key sections
	expectedSubstrings := []string{
		"=== Load Test Results ===",
		"Verdict:",
		"Ingest:",
		"Delivery:",
		"Memory:",
		"Thresholds:",
		"publish_throughput",
	}
	for _, s := range expectedSubstrings {
		if !strings.Contains(output, s) {
			t.Errorf("PrintSummary output missing %q\nOutput:\n%s", s, output)
		}
	}
}

func TestEvaluateComputesThroughput(t *testing.T) {
	eval := NewEvaluator(Thresholds{})
	pub := PublishStats{
		Attempted: 10000,
		Succeeded: 9500,
		Failed:    500,
	}
	cfg := RunConfig{
		Duration: 10 * time.Second,
	}

	r := eval.Evaluate(pub, SystemMetrics{}, cfg)

	expectedThroughput := 950.0 // 9500 / 10s
	if r.Publish.ThroughputAvg != expectedThroughput {
		t.Errorf("throughput: got %.1f, want %.1f", r.Publish.ThroughputAvg, expectedThroughput)
	}

	expectedErrorRate := 5.0 // 500 / 10000 * 100
	if r.Publish.ErrorRatePct != expectedErrorRate {
		t.Errorf("error rate: got %.1f%%, want %.1f%%", r.Publish.ErrorRatePct, expectedErrorRate)
	}
}

func TestEvaluateZeroDuration(t *testing.T) {
	eval := NewEvaluator(Thresholds{})
	pub := PublishStats{
		Attempted: 100,
		Succeeded: 100,
	}
	cfg := RunConfig{
		Duration: 0,
	}

	r := eval.Evaluate(pub, SystemMetrics{}, cfg)

	if r.Publish.ThroughputAvg != 0 {
		t.Errorf("throughput with zero duration should be 0, got %.1f", r.Publish.ThroughputAvg)
	}
}

func TestEvaluateStartedAtFormat(t *testing.T) {
	eval := NewEvaluator(Thresholds{})
	cfg := RunConfig{
		StartedAt: time.Date(2026, 2, 21, 14, 30, 0, 0, time.UTC),
		Duration:  10 * time.Second,
	}

	r := eval.Evaluate(PublishStats{}, SystemMetrics{}, cfg)

	expected := "2026-02-21T14:30:00Z"
	if r.StartedAt != expected {
		t.Errorf("started_at: got %q, want %q", r.StartedAt, expected)
	}
}

func TestSoakThresholds(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MaxMemoryGrowthPct:    20,
		MaxGoroutineGrowthPct: 10,
	})
	sys := SystemMetrics{
		MemoryGrowthPct:    25, // 25% > 20% threshold -> FAIL
		GoroutineGrowthPct: 5,  // 5% < 10% threshold -> PASS
	}
	cfg := RunConfig{
		Duration: 30 * time.Minute,
	}

	r := eval.Evaluate(PublishStats{}, sys, cfg)

	if r.Verdict != "FAIL" {
		t.Errorf("expected FAIL due to memory growth, got %s", r.Verdict)
	}
	if r.Thresholds["memory_growth_pct"].Pass {
		t.Error("memory growth should fail")
	}
	if !r.Thresholds["goroutine_growth_pct"].Pass {
		t.Error("goroutine growth should pass")
	}
}

func TestSoakThresholdsSkippedWhenZero(t *testing.T) {
	eval := NewEvaluator(Thresholds{
		MaxMemoryGrowthPct:    0,
		MaxGoroutineGrowthPct: 0,
	})
	cfg := RunConfig{
		Duration: 10 * time.Second,
	}

	r := eval.Evaluate(PublishStats{}, SystemMetrics{}, cfg)

	if _, ok := r.Thresholds["memory_growth_pct"]; ok {
		t.Error("memory_growth_pct should be skipped when threshold is 0")
	}
	if _, ok := r.Thresholds["goroutine_growth_pct"]; ok {
		t.Error("goroutine_growth_pct should be skipped when threshold is 0")
	}
}
