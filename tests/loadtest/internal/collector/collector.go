package collector

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

// SystemMetrics holds scraped Prometheus metric values.
type SystemMetrics struct {
	IngestEventsTotal    map[string]float64 // keyed by status label
	IngestLatencyP95     float64            // seconds
	DeliverySuccessTotal map[string]float64 // keyed by subscription_id
	DeliveryRetriesTotal map[string]float64 // keyed by subscription_id
	DeliveryDLQTotal     map[string]float64 // keyed by subscription_id
	DeliveryLatencyP95   float64            // seconds
	ConsumerLag          map[string]float64 // keyed by subscription_id
	IngestMemoryBytes    float64
	DeliveryMemoryBytes  float64
}

// Collector scrapes Prometheus /metrics endpoints and extracts key values.
type Collector struct {
	ingestURL   string
	deliveryURL string
	client      *http.Client
}

// NewCollector creates a Collector for the given ingest and delivery service URLs.
func NewCollector(ingestURL, deliveryURL string) *Collector {
	return &Collector{
		ingestURL:   ingestURL,
		deliveryURL: deliveryURL,
		client:      &http.Client{Timeout: 10 * time.Second},
	}
}

// Scrape fetches metrics from both ingest and delivery services and parses them.
func (c *Collector) Scrape() (SystemMetrics, error) {
	m := SystemMetrics{
		IngestEventsTotal:    make(map[string]float64),
		DeliverySuccessTotal: make(map[string]float64),
		DeliveryRetriesTotal: make(map[string]float64),
		DeliveryDLQTotal:     make(map[string]float64),
		ConsumerLag:          make(map[string]float64),
	}

	// Scrape ingest
	ingestFamilies, err := c.scrapeEndpoint(c.ingestURL + "/metrics")
	if err != nil {
		return m, fmt.Errorf("scrape ingest: %w", err)
	}
	c.extractIngestMetrics(ingestFamilies, &m)

	// Scrape delivery
	deliveryFamilies, err := c.scrapeEndpoint(c.deliveryURL + "/metrics")
	if err != nil {
		return m, fmt.Errorf("scrape delivery: %w", err)
	}
	c.extractDeliveryMetrics(deliveryFamilies, &m)

	return m, nil
}

// WaitForLag polls delivery_consumer_lag for the given subscription until
// the lag is <= target or the context is cancelled.
func (c *Collector) WaitForLag(ctx context.Context, subscriptionID string, target float64, pollInterval time.Duration) error {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		families, err := c.scrapeEndpoint(c.deliveryURL + "/metrics")
		if err != nil {
			// Transient scrape errors are tolerable; keep polling.
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
				continue
			}
		}

		lag := extractGaugeByLabel(families, "delivery_consumer_lag", "subscription_id", subscriptionID)
		if math.IsNaN(lag) || lag <= target {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for consumer lag to reach %.0f (current: %.0f) for subscription %s", target, lag, subscriptionID)
		case <-ticker.C:
		}
	}
}

func (c *Collector) scrapeEndpoint(url string) (map[string]*dto.MetricFamily, error) {
	resp, err := c.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("GET %s: status %d: %s", url, resp.StatusCode, body)
	}

	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse metrics from %s: %w", url, err)
	}
	return families, nil
}

func (c *Collector) extractIngestMetrics(families map[string]*dto.MetricFamily, m *SystemMetrics) {
	// ingest_events_total{status=...}
	if fam, ok := families["ingest_events_total"]; ok {
		for _, metric := range fam.GetMetric() {
			status := getLabelValue(metric, "status")
			m.IngestEventsTotal[status] = metric.GetCounter().GetValue()
		}
	}

	// ingest_latency_seconds (histogram) - extract p95
	m.IngestLatencyP95 = extractHistogramQuantile(families, "ingest_latency_seconds", 0.95)

	// process_resident_memory_bytes
	m.IngestMemoryBytes = extractSingleGauge(families, "process_resident_memory_bytes")
}

func (c *Collector) extractDeliveryMetrics(families map[string]*dto.MetricFamily, m *SystemMetrics) {
	// delivery_success_total{subscription_id=...}
	if fam, ok := families["delivery_success_total"]; ok {
		for _, metric := range fam.GetMetric() {
			subID := getLabelValue(metric, "subscription_id")
			m.DeliverySuccessTotal[subID] = metric.GetCounter().GetValue()
		}
	}

	// delivery_retries_total{subscription_id=...}
	if fam, ok := families["delivery_retries_total"]; ok {
		for _, metric := range fam.GetMetric() {
			subID := getLabelValue(metric, "subscription_id")
			m.DeliveryRetriesTotal[subID] = metric.GetCounter().GetValue()
		}
	}

	// delivery_dlq_total{subscription_id=...}
	if fam, ok := families["delivery_dlq_total"]; ok {
		for _, metric := range fam.GetMetric() {
			subID := getLabelValue(metric, "subscription_id")
			m.DeliveryDLQTotal[subID] = metric.GetCounter().GetValue()
		}
	}

	// delivery_latency_seconds (histogram) - extract p95
	m.DeliveryLatencyP95 = extractHistogramQuantile(families, "delivery_latency_seconds", 0.95)

	// delivery_consumer_lag{subscription_id=...}
	if fam, ok := families["delivery_consumer_lag"]; ok {
		for _, metric := range fam.GetMetric() {
			subID := getLabelValue(metric, "subscription_id")
			m.ConsumerLag[subID] = metric.GetGauge().GetValue()
		}
	}

	// process_resident_memory_bytes
	m.DeliveryMemoryBytes = extractSingleGauge(families, "process_resident_memory_bytes")
}

// getLabelValue returns the value of the given label name, or "" if not found.
func getLabelValue(metric *dto.Metric, name string) string {
	for _, lp := range metric.GetLabel() {
		if lp.GetName() == name {
			return lp.GetValue()
		}
	}
	return ""
}

// extractSingleGauge returns the first gauge value for the given metric family.
func extractSingleGauge(families map[string]*dto.MetricFamily, name string) float64 {
	fam, ok := families[name]
	if !ok {
		return 0
	}
	metrics := fam.GetMetric()
	if len(metrics) == 0 {
		return 0
	}
	return metrics[0].GetGauge().GetValue()
}

// extractGaugeByLabel returns the gauge value for a metric with the given label.
func extractGaugeByLabel(families map[string]*dto.MetricFamily, metricName, labelName, labelValue string) float64 {
	fam, ok := families[metricName]
	if !ok {
		return math.NaN()
	}
	for _, metric := range fam.GetMetric() {
		if getLabelValue(metric, labelName) == labelValue {
			return metric.GetGauge().GetValue()
		}
	}
	return math.NaN()
}

// extractHistogramQuantile approximates a quantile from histogram bucket data.
// It looks for a summary quantile first, then falls back to histogram bucket interpolation.
func extractHistogramQuantile(families map[string]*dto.MetricFamily, name string, quantile float64) float64 {
	fam, ok := families[name]
	if !ok {
		return 0
	}

	for _, metric := range fam.GetMetric() {
		// Check if it's a summary with quantiles
		if s := metric.GetSummary(); s != nil {
			for _, q := range s.GetQuantile() {
				if q.GetQuantile() == quantile {
					return q.GetValue()
				}
			}
		}

		// Fall back to histogram bucket interpolation
		if h := metric.GetHistogram(); h != nil {
			return interpolateHistogram(h, quantile)
		}
	}
	return 0
}

// interpolateHistogram estimates a quantile value from histogram buckets using
// linear interpolation (the same approach Prometheus uses).
func interpolateHistogram(h *dto.Histogram, quantile float64) float64 {
	totalCount := h.GetSampleCount()
	if totalCount == 0 {
		return 0
	}

	targetRank := quantile * float64(totalCount)
	buckets := h.GetBucket()

	var prevCount uint64
	var prevBound float64

	for _, b := range buckets {
		upperBound := b.GetUpperBound()
		cumCount := b.GetCumulativeCount()

		if float64(cumCount) >= targetRank {
			// Linear interpolation within this bucket
			countInBucket := float64(cumCount - prevCount)
			if countInBucket == 0 {
				return upperBound
			}
			rankInBucket := targetRank - float64(prevCount)
			fraction := rankInBucket / countInBucket
			return prevBound + fraction*(upperBound-prevBound)
		}

		prevCount = cumCount
		prevBound = upperBound
	}

	// If we didn't find the quantile in any bucket, return the last bucket boundary
	if len(buckets) > 0 {
		return buckets[len(buckets)-1].GetUpperBound()
	}
	return 0
}
