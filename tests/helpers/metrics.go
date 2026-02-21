package helpers

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"testing"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)


// MetricKey identifies a metric by name and label set.
type MetricKey struct {
	Name   string
	Labels map[string]string
}

// Baseline is a snapshot of metric values captured at a point in time.
type Baseline map[string]float64

// baselineKey builds a unique, deterministic string key from a MetricKey.
func baselineKey(mk MetricKey) string {
	keys := make([]string, 0, len(mk.Labels))
	for k := range mk.Labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(mk.Name)
	for _, k := range keys {
		b.WriteByte('|')
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(mk.Labels[k])
	}
	return b.String()
}

// ScrapeMetric fetches the /metrics endpoint from metricsURL and returns the
// value for the given metric name with matching labels.
// For counters it returns the counter value; for gauges the gauge value;
// for histograms the sample count.
func ScrapeMetric(metricsURL, name string, labels map[string]string) (float64, error) {
	families, err := scrapeAll(metricsURL)
	if err != nil {
		return 0, err
	}
	return findMetricValue(families, name, labels)
}

// CaptureBaseline snapshots the current values of the listed metrics.
func CaptureBaseline(metricsURL string, keys []MetricKey) (Baseline, error) {
	families, err := scrapeAll(metricsURL)
	if err != nil {
		return nil, err
	}
	bl := make(Baseline, len(keys))
	for _, mk := range keys {
		val, err := findMetricValue(families, mk.Name, mk.Labels)
		if err != nil {
			// metric may not exist yet; baseline it at 0
			val = 0
		}
		bl[baselineKey(mk)] = val
	}
	return bl, nil
}

// AssertMetricDelta asserts that the metric identified by name+labels has
// changed by exactly expectedDelta since the baseline was captured.
func AssertMetricDelta(t *testing.T, metricsURL, name string, labels map[string]string, bl Baseline, expectedDelta float64) {
	t.Helper()

	current, err := ScrapeMetric(metricsURL, name, labels)
	if err != nil {
		t.Errorf("scrape metric %s: %v", name, err)
		return
	}

	mk := MetricKey{Name: name, Labels: labels}
	prev := bl[baselineKey(mk)]
	delta := current - prev

	if math.Abs(delta-expectedDelta) > 0.001 {
		t.Errorf("metric %s (labels=%v): expected delta %.1f, got %.1f (prev=%.1f, current=%.1f)",
			name, labels, expectedDelta, delta, prev, current)
	}
}

// scrapeAll fetches and parses the Prometheus text exposition from a URL.
func scrapeAll(metricsURL string) (map[string]*dto.MetricFamily, error) {
	// Use a fresh client to avoid connection pooling issues across different servers.
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Get(metricsURL)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", metricsURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: status %d", metricsURL, resp.StatusCode)
	}

	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(resp.Body)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("parse metrics from %s: %w", metricsURL, err)
	}
	return families, nil
}

// findMetricValue locates the value of a metric by name and label set.
func findMetricValue(families map[string]*dto.MetricFamily, name string, labels map[string]string) (float64, error) {
	family, ok := families[name]
	if !ok {
		return 0, fmt.Errorf("metric %q not found", name)
	}

	for _, m := range family.GetMetric() {
		if labelsMatch(m.GetLabel(), labels) {
			switch {
			case m.GetCounter() != nil:
				return m.GetCounter().GetValue(), nil
			case m.GetGauge() != nil:
				return m.GetGauge().GetValue(), nil
			case m.GetHistogram() != nil:
				return float64(m.GetHistogram().GetSampleCount()), nil
			case m.GetUntyped() != nil:
				return m.GetUntyped().GetValue(), nil
			}
		}
	}

	return 0, fmt.Errorf("metric %q with labels %v not found", name, labels)
}

// labelsMatch returns true if the metric's labels contain all the expected labels.
func labelsMatch(metricLabels []*dto.LabelPair, expected map[string]string) bool {
	if len(expected) == 0 {
		return true
	}
	actual := make(map[string]string, len(metricLabels))
	for _, lp := range metricLabels {
		actual[lp.GetName()] = lp.GetValue()
	}
	for k, v := range expected {
		if actual[k] != v {
			return false
		}
	}
	return true
}
