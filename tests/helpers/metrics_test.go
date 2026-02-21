package helpers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const sampleMetrics = `# HELP ingest_events_total Total ingested events
# TYPE ingest_events_total counter
ingest_events_total{topic="orders",status="ok"} 42
ingest_events_total{topic="orders",status="error"} 3
ingest_events_total{topic="users",status="ok"} 10
# HELP delivery_success_total Total successful deliveries
# TYPE delivery_success_total counter
delivery_success_total{topic="orders",subscription_id="sub-1"} 38
delivery_success_total{topic="orders",subscription_id="sub-2"} 15
# HELP delivery_latency_seconds Delivery latency histogram
# TYPE delivery_latency_seconds histogram
delivery_latency_seconds_bucket{topic="orders",subscription_id="sub-1",le="0.01"} 10
delivery_latency_seconds_bucket{topic="orders",subscription_id="sub-1",le="0.05"} 30
delivery_latency_seconds_bucket{topic="orders",subscription_id="sub-1",le="0.1"} 35
delivery_latency_seconds_bucket{topic="orders",subscription_id="sub-1",le="+Inf"} 38
delivery_latency_seconds_sum{topic="orders",subscription_id="sub-1"} 1.23
delivery_latency_seconds_count{topic="orders",subscription_id="sub-1"} 38
# HELP my_gauge A gauge metric
# TYPE my_gauge gauge
my_gauge{env="prod"} 99.5
`

func newTestServer(body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(body))
	}))
}

func TestScrapeMetric_Counter(t *testing.T) {
	ts := newTestServer(sampleMetrics)
	defer ts.Close()

	val, err := ScrapeMetric(ts.URL, "ingest_events_total", map[string]string{"topic": "orders", "status": "ok"})
	if err != nil {
		t.Fatalf("ScrapeMetric: %v", err)
	}
	if val != 42 {
		t.Errorf("expected 42, got %f", val)
	}
}

func TestScrapeMetric_CounterWithDifferentLabels(t *testing.T) {
	ts := newTestServer(sampleMetrics)
	defer ts.Close()

	val, err := ScrapeMetric(ts.URL, "ingest_events_total", map[string]string{"topic": "orders", "status": "error"})
	if err != nil {
		t.Fatalf("ScrapeMetric: %v", err)
	}
	if val != 3 {
		t.Errorf("expected 3, got %f", val)
	}
}

func TestScrapeMetric_Gauge(t *testing.T) {
	ts := newTestServer(sampleMetrics)
	defer ts.Close()

	val, err := ScrapeMetric(ts.URL, "my_gauge", map[string]string{"env": "prod"})
	if err != nil {
		t.Fatalf("ScrapeMetric: %v", err)
	}
	if val != 99.5 {
		t.Errorf("expected 99.5, got %f", val)
	}
}

func TestScrapeMetric_Histogram(t *testing.T) {
	ts := newTestServer(sampleMetrics)
	defer ts.Close()

	val, err := ScrapeMetric(ts.URL, "delivery_latency_seconds", map[string]string{"topic": "orders", "subscription_id": "sub-1"})
	if err != nil {
		t.Fatalf("ScrapeMetric: %v", err)
	}
	// Should return sample count
	if val != 38 {
		t.Errorf("expected 38 (sample count), got %f", val)
	}
}

func TestScrapeMetric_NotFound(t *testing.T) {
	ts := newTestServer(sampleMetrics)
	defer ts.Close()

	_, err := ScrapeMetric(ts.URL, "nonexistent_metric", nil)
	if err == nil {
		t.Fatal("expected error for nonexistent metric")
	}
}

func TestScrapeMetric_LabelMismatch(t *testing.T) {
	ts := newTestServer(sampleMetrics)
	defer ts.Close()

	_, err := ScrapeMetric(ts.URL, "ingest_events_total", map[string]string{"topic": "nonexistent"})
	if err == nil {
		t.Fatal("expected error for label mismatch")
	}
}

func TestCaptureBaseline(t *testing.T) {
	ts := newTestServer(sampleMetrics)
	defer ts.Close()

	keys := []MetricKey{
		{Name: "ingest_events_total", Labels: map[string]string{"topic": "orders", "status": "ok"}},
		{Name: "delivery_success_total", Labels: map[string]string{"topic": "orders", "subscription_id": "sub-1"}},
		{Name: "nonexistent_metric", Labels: nil}, // should baseline at 0
	}

	bl, err := CaptureBaseline(ts.URL, keys)
	if err != nil {
		t.Fatalf("CaptureBaseline: %v", err)
	}

	if len(bl) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(bl))
	}

	k1 := baselineKey(keys[0])
	if bl[k1] != 42 {
		t.Errorf("ingest_events_total baseline: expected 42, got %f", bl[k1])
	}

	k2 := baselineKey(keys[1])
	if bl[k2] != 38 {
		t.Errorf("delivery_success_total baseline: expected 38, got %f", bl[k2])
	}

	k3 := baselineKey(keys[2])
	if bl[k3] != 0 {
		t.Errorf("nonexistent baseline: expected 0, got %f", bl[k3])
	}
}

func TestAssertMetricDelta(t *testing.T) {
	// Serve "before" metrics
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		if callCount == 0 {
			w.Write([]byte(`# TYPE my_counter counter
my_counter{env="test"} 10
`))
		} else {
			w.Write([]byte(`# TYPE my_counter counter
my_counter{env="test"} 15
`))
		}
		callCount++
	}))
	defer ts.Close()

	keys := []MetricKey{{Name: "my_counter", Labels: map[string]string{"env": "test"}}}
	bl, err := CaptureBaseline(ts.URL, keys)
	if err != nil {
		t.Fatalf("CaptureBaseline: %v", err)
	}

	// This should pass (delta = 15 - 10 = 5)
	AssertMetricDelta(t, ts.URL, "my_counter", map[string]string{"env": "test"}, bl, 5)
}

func TestScrapeMetric_NilLabelsMatchesFirst(t *testing.T) {
	ts := newTestServer(`# TYPE simple_counter counter
simple_counter 7
`)
	defer ts.Close()

	val, err := ScrapeMetric(ts.URL, "simple_counter", nil)
	if err != nil {
		t.Fatalf("ScrapeMetric: %v", err)
	}
	if val != 7 {
		t.Errorf("expected 7, got %f", val)
	}
}
