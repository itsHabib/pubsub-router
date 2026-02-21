package ingest

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"pubsub-router/internal/core"
	"pubsub-router/internal/metrics"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
)

const maxRequestBodySize = 2 * 1024 * 1024 // 2 MB

// Server holds the ingest service dependencies.
type Server struct {
	producer   EventProducer
	topicCache *TopicCache
	registry   *prometheus.Registry

	eventsTotal   *prometheus.CounterVec
	latency       *prometheus.HistogramVec
	errorsTotal   *prometheus.CounterVec
}

// NewServer creates a new ingest Server.
func NewServer(producer EventProducer, topicCache *TopicCache, registry *prometheus.Registry) *Server {
	eventsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ingest_events_total",
		Help: "Total number of ingested events",
	}, []string{"topic", "status"})

	latency := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "ingest_latency_seconds",
		Help:    "Ingest request latency in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"topic"})

	errorsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ingest_errors_total",
		Help: "Total number of ingest errors",
	}, []string{"topic", "error_type"})

	registry.MustRegister(eventsTotal, latency, errorsTotal)

	return &Server{
		producer:    producer,
		topicCache:  topicCache,
		registry:    registry,
		eventsTotal: eventsTotal,
		latency:     latency,
		errorsTotal: errorsTotal,
	}
}

// RegisterRoutes registers the ingest HTTP routes on the given mux.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/events", s.handlePublish)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.Handle("GET /metrics", metrics.Handler(s.registry))
}

func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	// Determine topic
	topic := r.URL.Query().Get("topic")
	if topic == "" {
		topic = r.Header.Get("X-PubSub-Topic")
	}

	// Read body with size limit
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodySize)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if len(body) >= maxRequestBodySize {
			s.errorsTotal.WithLabelValues(topic, "payload_too_large").Inc()
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Request body exceeds 2 MB limit", nil)
			return
		}
		s.errorsTotal.WithLabelValues(topic, "payload_too_large").Inc()
		writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Request body exceeds 2 MB limit", nil)
		return
	}

	// Parse envelope
	var envelope core.EventEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		s.errorsTotal.WithLabelValues(topic, "invalid_json").Inc()
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON body", map[string]string{"body": "invalid JSON"})
		return
	}

	// Validate
	if fieldErrors := ValidateEnvelope(&envelope, topic); fieldErrors != nil {
		// Check if payload is too large specifically
		if _, ok := fieldErrors["payload"]; ok && len(fieldErrors) == 1 {
			s.errorsTotal.WithLabelValues(topic, "payload_too_large").Inc()
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Payload exceeds 1 MB limit", fieldErrors)
			return
		}
		s.errorsTotal.WithLabelValues(topic, "validation").Inc()
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Event envelope validation failed", fieldErrors)
		return
	}

	// Check topic exists in cache
	if !s.topicCache.HasTopic(topic) {
		s.errorsTotal.WithLabelValues(topic, "not_found").Inc()
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Topic not found: "+topic, nil)
		return
	}

	// Auto-fill ID and Time
	if envelope.ID == "" {
		envelope.ID = uuid.New().String()
	}
	if envelope.Time.IsZero() {
		envelope.Time = time.Now().UTC()
	}

	// Publish to Kafka
	partition, offset, err := s.producer.Publish(r.Context(), topic, &envelope)
	if err != nil {
		slog.Error("kafka produce failed", slog.String("topic", topic), slog.String("error", err.Error()))
		s.errorsTotal.WithLabelValues(topic, "kafka").Inc()
		s.eventsTotal.WithLabelValues(topic, "error").Inc()
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Kafka broker unreachable", nil)
		return
	}

	// Record metrics
	elapsed := time.Since(start).Seconds()
	s.latency.WithLabelValues(topic).Observe(elapsed)
	s.eventsTotal.WithLabelValues(topic, "success").Inc()

	// Return success
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"id":        envelope.ID,
		"topic":     topic,
		"partition": partition,
		"offset":    offset,
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeError(w http.ResponseWriter, status int, code, message string, details map[string]string) {
	resp := map[string]interface{}{
		"error":   code,
		"message": message,
	}
	if details != nil {
		resp["details"] = details
	} else {
		resp["details"] = map[string]string{}
	}
	writeJSON(w, status, resp)
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
