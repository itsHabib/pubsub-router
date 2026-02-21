package fakereceiver

import (
	"encoding/json"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// HTTPServer provides the inspection and control API for the fake receiver.
type HTTPServer struct {
	receiver *Receiver
	registry *prometheus.Registry

	eventsTotal *prometheus.CounterVec
	errorsTotal *prometheus.CounterVec
}

// NewHTTPServer creates a new HTTP inspection server for the given receiver.
func NewHTTPServer(receiver *Receiver) *HTTPServer {
	reg := prometheus.NewRegistry()

	eventsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "fake_receiver_events_total",
		Help: "Total events received by the fake receiver",
	}, []string{"subscription_id"})

	errorsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "fake_receiver_errors_total",
		Help: "Total errors returned by the fake receiver",
	}, []string{"subscription_id", "mode"})

	reg.MustRegister(eventsTotal, errorsTotal)

	return &HTTPServer{
		receiver:    receiver,
		registry:    reg,
		eventsTotal: eventsTotal,
		errorsTotal: errorsTotal,
	}
}

// RegisterRoutes adds the inspection API routes to a ServeMux.
func (s *HTTPServer) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /events", s.handleGetEvents)
	mux.HandleFunc("GET /events/count", s.handleGetEventsCount)
	mux.HandleFunc("DELETE /events", s.handleDeleteEvents)
	mux.HandleFunc("GET /config", s.handleGetConfig)
	mux.HandleFunc("PUT /config", s.handlePutConfig)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.Handle("GET /metrics", promhttp.HandlerFor(s.registry, promhttp.HandlerOpts{}))
}

func (s *HTTPServer) handleGetEvents(w http.ResponseWriter, r *http.Request) {
	subID := r.URL.Query().Get("subscription_id")

	var events []ReceivedEvent
	if subID != "" {
		events = s.receiver.Store().BySubscriptionID(subID)
	} else {
		events = s.receiver.Store().All()
	}
	if events == nil {
		events = []ReceivedEvent{}
	}

	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (s *HTTPServer) handleGetEventsCount(w http.ResponseWriter, _ *http.Request) {
	count := s.receiver.Store().Count()
	writeJSON(w, http.StatusOK, map[string]any{"count": count})
}

func (s *HTTPServer) handleDeleteEvents(w http.ResponseWriter, _ *http.Request) {
	s.receiver.ResetState()
	w.WriteHeader(http.StatusNoContent)
}

func (s *HTTPServer) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg := s.receiver.GetConfig()
	writeJSON(w, http.StatusOK, cfg)
}

func (s *HTTPServer) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg FailureConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	// Validate mode
	switch cfg.Mode {
	case ModeSuccess, ModeFailFirstN, ModeAlwaysFail, ModeDelay:
		// valid
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid mode: must be success, fail_first_n, always_fail, or delay",
		})
		return
	}

	if cfg.FailCode == "" {
		cfg.FailCode = "UNAVAILABLE"
	}

	s.receiver.SetConfig(cfg)
	writeJSON(w, http.StatusOK, cfg)
}

func (s *HTTPServer) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
