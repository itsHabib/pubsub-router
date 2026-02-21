package delivery

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"pubsub-router/internal/metrics"
)

// Server is the HTTP server for the delivery service.
type Server struct {
	registry *prometheus.Registry
}

// NewServer creates a delivery HTTP server.
func NewServer(registry *prometheus.Registry) *Server {
	return &Server{registry: registry}
}

// RegisterRoutes registers the delivery service HTTP routes onto mux.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.Handle("GET /metrics", metrics.Handler(s.registry))
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}
