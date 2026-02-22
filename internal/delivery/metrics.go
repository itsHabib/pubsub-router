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

	GRPCCallSeconds  *prometheus.HistogramVec
	BatchSize        *prometheus.HistogramVec
	RetryBackoff     *prometheus.HistogramVec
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
			Buckets: []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0},
		}, []string{"subscription_id", "outcome"}),

		ConsumerLag: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "delivery_consumer_lag",
			Help: "Current consumer lag (messages behind) per subscription.",
		}, []string{"subscription_id"}),

		GRPCCallSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "delivery_grpc_call_seconds",
			Help:    "Duration of individual gRPC delivery call in seconds.",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 5.0},
		}, []string{"subscription_id", "status"}),

		BatchSize: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "delivery_batch_size",
			Help:    "Number of records returned per PollFetches call.",
			Buckets: []float64{1, 5, 10, 25, 50, 100, 250, 500},
		}, []string{"subscription_id"}),

		RetryBackoff: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "delivery_retry_backoff_seconds",
			Help:    "Actual backoff sleep duration per retry attempt in seconds.",
			Buckets: []float64{0.1, 0.5, 1.0, 2.0, 5.0, 10.0, 30.0},
		}, []string{"subscription_id"}),
	}

	reg.MustRegister(
		m.SuccessTotal,
		m.RetriesTotal,
		m.DLQTotal,
		m.FilteredTotal,
		m.Latency,
		m.ConsumerLag,
		m.GRPCCallSeconds,
		m.BatchSize,
		m.RetryBackoff,
	)

	return m
}
