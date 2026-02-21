package delivery

import (
	"github.com/prometheus/client_golang/prometheus"
)

// Metrics holds all Prometheus metrics for the delivery service.
type Metrics struct {
	SuccessTotal  *prometheus.CounterVec
	RetriesTotal  *prometheus.CounterVec
	DLQTotal      *prometheus.CounterVec
	FilteredTotal *prometheus.CounterVec
	Latency       *prometheus.HistogramVec
	ConsumerLag   *prometheus.GaugeVec
}

// NewMetrics creates and registers all delivery metrics with the given registry.
func NewMetrics(reg *prometheus.Registry) *Metrics {
	m := &Metrics{
		SuccessTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "delivery_success_total",
			Help: "Total number of successfully delivered events.",
		}, []string{"subscription_id"}),

		RetriesTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "delivery_retries_total",
			Help: "Total number of delivery retry attempts.",
		}, []string{"subscription_id"}),

		DLQTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "delivery_dlq_total",
			Help: "Total number of events routed to the dead-letter queue.",
		}, []string{"subscription_id"}),

		FilteredTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "delivery_filtered_total",
			Help: "Total number of events filtered out by subscription attribute filters.",
		}, []string{"subscription_id"}),

		Latency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "delivery_latency_seconds",
			Help:    "Delivery latency from first attempt to final outcome.",
			Buckets: prometheus.DefBuckets,
		}, []string{"subscription_id", "outcome"}),

		ConsumerLag: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "delivery_consumer_lag",
			Help: "Current consumer lag (messages behind) per subscription.",
		}, []string{"subscription_id"}),
	}

	reg.MustRegister(
		m.SuccessTotal,
		m.RetriesTotal,
		m.DLQTotal,
		m.FilteredTotal,
		m.Latency,
		m.ConsumerLag,
	)

	return m
}
