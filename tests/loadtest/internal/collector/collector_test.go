package collector

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const sampleIngestMetrics = `# HELP ingest_events_total Total number of ingested events.
# TYPE ingest_events_total counter
ingest_events_total{topic="loadtest",status="success"} 5000
ingest_events_total{topic="loadtest",status="error"} 12
# HELP ingest_latency_seconds Ingest latency histogram.
# TYPE ingest_latency_seconds histogram
ingest_latency_seconds_bucket{topic="loadtest",le="0.001"} 100
ingest_latency_seconds_bucket{topic="loadtest",le="0.005"} 2000
ingest_latency_seconds_bucket{topic="loadtest",le="0.01"} 4500
ingest_latency_seconds_bucket{topic="loadtest",le="0.025"} 4900
ingest_latency_seconds_bucket{topic="loadtest",le="0.05"} 5000
ingest_latency_seconds_bucket{topic="loadtest",le="0.1"} 5012
ingest_latency_seconds_bucket{topic="loadtest",le="+Inf"} 5012
ingest_latency_seconds_sum{topic="loadtest"} 30.5
ingest_latency_seconds_count{topic="loadtest"} 5012
# HELP process_resident_memory_bytes Resident memory size in bytes.
# TYPE process_resident_memory_bytes gauge
process_resident_memory_bytes 89128960
`

const sampleDeliveryMetrics = `# HELP delivery_success_total Total successfully delivered events.
# TYPE delivery_success_total counter
delivery_success_total{subscription_id="sub-1"} 4800
delivery_success_total{subscription_id="sub-2"} 4750
# HELP delivery_retries_total Total delivery retry attempts.
# TYPE delivery_retries_total counter
delivery_retries_total{subscription_id="sub-1"} 50
delivery_retries_total{subscription_id="sub-2"} 30
# HELP delivery_dlq_total Total events routed to DLQ.
# TYPE delivery_dlq_total counter
delivery_dlq_total{subscription_id="sub-1"} 5
delivery_dlq_total{subscription_id="sub-2"} 3
# HELP delivery_latency_seconds Delivery latency histogram.
# TYPE delivery_latency_seconds histogram
delivery_latency_seconds_bucket{subscription_id="sub-1",outcome="success",le="0.001"} 50
delivery_latency_seconds_bucket{subscription_id="sub-1",outcome="success",le="0.005"} 1000
delivery_latency_seconds_bucket{subscription_id="sub-1",outcome="success",le="0.01"} 3000
delivery_latency_seconds_bucket{subscription_id="sub-1",outcome="success",le="0.025"} 4500
delivery_latency_seconds_bucket{subscription_id="sub-1",outcome="success",le="0.05"} 4800
delivery_latency_seconds_bucket{subscription_id="sub-1",outcome="success",le="0.1"} 4800
delivery_latency_seconds_bucket{subscription_id="sub-1",outcome="success",le="+Inf"} 4800
delivery_latency_seconds_sum{subscription_id="sub-1",outcome="success"} 40.2
delivery_latency_seconds_count{subscription_id="sub-1",outcome="success"} 4800
# HELP delivery_consumer_lag Current consumer lag per subscription.
# TYPE delivery_consumer_lag gauge
delivery_consumer_lag{subscription_id="sub-1"} 0
delivery_consumer_lag{subscription_id="sub-2"} 150
# HELP process_resident_memory_bytes Resident memory size in bytes.
# TYPE process_resident_memory_bytes gauge
process_resident_memory_bytes 125829120
`

func TestScrape_Counters(t *testing.T) {
	ingest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(sampleIngestMetrics))
	}))
	defer ingest.Close()

	delivery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(sampleDeliveryMetrics))
	}))
	defer delivery.Close()

	c := NewCollector(ingest.URL, delivery.URL)
	m, err := c.Scrape()
	if err != nil {
		t.Fatalf("Scrape() error: %v", err)
	}

	// Ingest counters
	if m.IngestEventsTotal["success"] != 5000 {
		t.Errorf("IngestEventsTotal[success] = %v, want 5000", m.IngestEventsTotal["success"])
	}
	if m.IngestEventsTotal["error"] != 12 {
		t.Errorf("IngestEventsTotal[error] = %v, want 12", m.IngestEventsTotal["error"])
	}

	// Delivery counters
	if m.DeliverySuccessTotal["sub-1"] != 4800 {
		t.Errorf("DeliverySuccessTotal[sub-1] = %v, want 4800", m.DeliverySuccessTotal["sub-1"])
	}
	if m.DeliverySuccessTotal["sub-2"] != 4750 {
		t.Errorf("DeliverySuccessTotal[sub-2] = %v, want 4750", m.DeliverySuccessTotal["sub-2"])
	}
	if m.DeliveryRetriesTotal["sub-1"] != 50 {
		t.Errorf("DeliveryRetriesTotal[sub-1] = %v, want 50", m.DeliveryRetriesTotal["sub-1"])
	}
	if m.DeliveryDLQTotal["sub-1"] != 5 {
		t.Errorf("DeliveryDLQTotal[sub-1] = %v, want 5", m.DeliveryDLQTotal["sub-1"])
	}
}

func TestScrape_Gauges(t *testing.T) {
	ingest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(sampleIngestMetrics))
	}))
	defer ingest.Close()

	delivery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(sampleDeliveryMetrics))
	}))
	defer delivery.Close()

	c := NewCollector(ingest.URL, delivery.URL)
	m, err := c.Scrape()
	if err != nil {
		t.Fatalf("Scrape() error: %v", err)
	}

	// Consumer lag
	if m.ConsumerLag["sub-1"] != 0 {
		t.Errorf("ConsumerLag[sub-1] = %v, want 0", m.ConsumerLag["sub-1"])
	}
	if m.ConsumerLag["sub-2"] != 150 {
		t.Errorf("ConsumerLag[sub-2] = %v, want 150", m.ConsumerLag["sub-2"])
	}

	// Memory
	if m.IngestMemoryBytes != 89128960 {
		t.Errorf("IngestMemoryBytes = %v, want 89128960", m.IngestMemoryBytes)
	}
	if m.DeliveryMemoryBytes != 125829120 {
		t.Errorf("DeliveryMemoryBytes = %v, want 125829120", m.DeliveryMemoryBytes)
	}
}

func TestScrape_HistogramQuantile(t *testing.T) {
	ingest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(sampleIngestMetrics))
	}))
	defer ingest.Close()

	delivery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(sampleDeliveryMetrics))
	}))
	defer delivery.Close()

	c := NewCollector(ingest.URL, delivery.URL)
	m, err := c.Scrape()
	if err != nil {
		t.Fatalf("Scrape() error: %v", err)
	}

	// Ingest p95: 95th percentile of 5012 samples
	// Target rank = 0.95 * 5012 = 4761.4
	// Bucket le=0.01 has 4500, le=0.025 has 4900
	// In the [0.01, 0.025] bucket: 400 samples, need rank 4761.4 - 4500 = 261.4
	// fraction = 261.4/400 = 0.6535; value = 0.01 + 0.6535 * 0.015 = 0.01980...
	if m.IngestLatencyP95 < 0.019 || m.IngestLatencyP95 > 0.021 {
		t.Errorf("IngestLatencyP95 = %v, want ~0.020 (between 0.019 and 0.021)", m.IngestLatencyP95)
	}

	// Delivery p95: 95th percentile of 4800 samples
	// Target rank = 0.95 * 4800 = 4560
	// Bucket le=0.01 has 3000, le=0.025 has 4500
	// In the [0.01, 0.025] bucket: 1500 samples, need rank 4560 - 3000 = 1560 -- exceeds 1500
	// Actually bucket le=0.025 has 4500 cumulative, le=0.05 has 4800
	// Target rank 4560 falls in [0.025, 0.05]: 300 samples, need 4560-4500=60
	// fraction = 60/300 = 0.2; value = 0.025 + 0.2*0.025 = 0.030
	if m.DeliveryLatencyP95 < 0.029 || m.DeliveryLatencyP95 > 0.031 {
		t.Errorf("DeliveryLatencyP95 = %v, want ~0.030 (between 0.029 and 0.031)", m.DeliveryLatencyP95)
	}
}

func TestWaitForLag_ReachesZero(t *testing.T) {
	callCount := 0

	delivery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")

		var lag float64
		switch {
		case callCount <= 1:
			lag = 500
		case callCount <= 2:
			lag = 100
		default:
			lag = 0
		}

		metricsText := `# HELP delivery_consumer_lag Current consumer lag per subscription.
# TYPE delivery_consumer_lag gauge
delivery_consumer_lag{subscription_id="sub-abc"} ` + formatFloat(lag) + "\n"

		w.Write([]byte(metricsText))
	}))
	defer delivery.Close()

	c := NewCollector("http://unused", delivery.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := c.WaitForLag(ctx, "sub-abc", 0, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("WaitForLag() error: %v", err)
	}

	if callCount < 3 {
		t.Errorf("expected at least 3 scrapes, got %d", callCount)
	}
}

func TestWaitForLag_Timeout(t *testing.T) {
	delivery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(`# HELP delivery_consumer_lag Current consumer lag per subscription.
# TYPE delivery_consumer_lag gauge
delivery_consumer_lag{subscription_id="sub-abc"} 999
`))
	}))
	defer delivery.Close()

	c := NewCollector("http://unused", delivery.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	err := c.WaitForLag(ctx, "sub-abc", 0, 10*time.Millisecond)
	if err == nil {
		t.Fatal("WaitForLag() expected timeout error, got nil")
	}
}

func TestScrape_EndpointError(t *testing.T) {
	// Point to a non-existent server
	c := NewCollector("http://127.0.0.1:1", "http://127.0.0.1:2")
	_, err := c.Scrape()
	if err == nil {
		t.Fatal("Scrape() expected error for unreachable endpoints, got nil")
	}
}

func formatFloat(f float64) string {
	if f == 0 {
		return "0"
	}
	return fmt.Sprintf("%g", f)
}
