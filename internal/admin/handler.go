package admin

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"pubsub-router/internal/core"
	"pubsub-router/internal/metrics"
)

type Server struct {
	store      *Store
	kafkaAdmin *KafkaAdmin
	registry   *prometheus.Registry
	logger     *slog.Logger
}

func NewServer(store *Store, kafkaAdmin *KafkaAdmin, registry *prometheus.Registry, logger *slog.Logger) *Server {
	return &Server{
		store:      store,
		kafkaAdmin: kafkaAdmin,
		registry:   registry,
		logger:     logger,
	}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/admin/topics", s.handleCreateTopic)
	mux.HandleFunc("GET /v1/admin/topics", s.handleListTopics)
	mux.HandleFunc("GET /v1/admin/topics/{id}", s.handleGetTopic)
	mux.HandleFunc("DELETE /v1/admin/topics/{id}", s.handleDeleteTopic)

	mux.HandleFunc("POST /v1/admin/subscriptions", s.handleCreateSubscription)
	mux.HandleFunc("GET /v1/admin/subscriptions", s.handleListSubscriptions)
	mux.HandleFunc("GET /v1/admin/subscriptions/{id}", s.handleGetSubscription)
	mux.HandleFunc("PATCH /v1/admin/subscriptions/{id}", s.handleUpdateSubscription)
	mux.HandleFunc("DELETE /v1/admin/subscriptions/{id}", s.handleDeleteSubscription)

	mux.HandleFunc("GET /v1/admin/config/version", s.handleGetConfigVersion)

	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.Handle("GET /metrics", metrics.Handler(s.registry))
}

func (s *Server) handleCreateTopic(w http.ResponseWriter, r *http.Request) {
	var req TopicCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body", nil)
		return
	}

	if errs := ValidateTopicCreate(req); len(errs) > 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "validation failed", errs)
		return
	}

	partitions := req.Partitions
	if partitions == 0 {
		partitions = 6
	}
	retentionHours := req.RetentionHours
	if retentionHours == 0 {
		retentionHours = 168
	}

	topic := core.Topic{
		ID:             uuid.New().String(),
		Name:           req.Name,
		Partitions:     partitions,
		RetentionHours: retentionHours,
		CreatedAt:      time.Now().UTC(),
	}

	if err := s.store.CreateTopic(r.Context(), topic); err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "CONFLICT", "topic with this name already exists", nil)
			return
		}
		s.logger.Error("create topic in store", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create topic", nil)
		return
	}

	retentionMs := int64(retentionHours) * 3600 * 1000
	if s.kafkaAdmin != nil {
		if err := s.kafkaAdmin.CreateTopic(r.Context(), topic.Name, partitions, retentionMs); err != nil {
			s.logger.Error("create kafka topic", "error", err)
			// rollback store
			_ = s.store.DeleteTopic(r.Context(), topic.ID)
			writeError(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "failed to create Kafka topic", nil)
			return
		}
	}

	if err := s.store.IncrConfigVersion(r.Context()); err != nil {
		s.logger.Error("incr config version", "error", err)
	}

	writeJSON(w, http.StatusCreated, map[string]any{"topic": topic})
}

func (s *Server) handleListTopics(w http.ResponseWriter, r *http.Request) {
	topics, err := s.store.ListTopics(r.Context())
	if err != nil {
		s.logger.Error("list topics", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list topics", nil)
		return
	}
	if topics == nil {
		topics = []core.Topic{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"topics": topics})
}

func (s *Server) handleGetTopic(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	topic, err := s.store.GetTopic(r.Context(), id)
	if err != nil {
		s.logger.Error("get topic", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get topic", nil)
		return
	}
	if topic == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "topic not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": topic})
}

func (s *Server) handleDeleteTopic(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	topic, err := s.store.GetTopic(r.Context(), id)
	if err != nil {
		s.logger.Error("get topic for delete", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get topic", nil)
		return
	}
	if topic == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "topic not found", nil)
		return
	}

	hasSubs, err := s.store.TopicHasSubscriptions(r.Context(), id)
	if err != nil {
		s.logger.Error("check subscriptions", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to check subscriptions", nil)
		return
	}
	if hasSubs {
		writeError(w, http.StatusConflict, "CONFLICT", "topic has active subscriptions", nil)
		return
	}

	if s.kafkaAdmin != nil {
		if err := s.kafkaAdmin.DeleteTopic(r.Context(), topic.Name); err != nil {
			s.logger.Error("delete kafka topic", "error", err)
			writeError(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "failed to delete Kafka topic", nil)
			return
		}
	}

	if err := s.store.DeleteTopic(r.Context(), id); err != nil {
		s.logger.Error("delete topic", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete topic", nil)
		return
	}

	if err := s.store.IncrConfigVersion(r.Context()); err != nil {
		s.logger.Error("incr config version", "error", err)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var req SubscriptionCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body", nil)
		return
	}

	if errs := ValidateSubscriptionCreate(req); len(errs) > 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "validation failed", errs)
		return
	}

	// Check topic exists
	topic, err := s.store.GetTopic(r.Context(), req.TopicID)
	if err != nil {
		s.logger.Error("get topic for subscription", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to verify topic", nil)
		return
	}
	if topic == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "topic not found", nil)
		return
	}

	now := time.Now().UTC()
	sub := core.Subscription{
		ID:                     uuid.New().String(),
		Name:                   req.Name,
		TopicID:                req.TopicID,
		Filter:                 req.Filter,
		TargetEndpoint:         req.TargetEndpoint,
		TargetMethod:           req.TargetMethod,
		RetryMaxAttempts:       orDefault(req.RetryMaxAttempts, 5),
		RetryInitialBackoffMs:  orDefault(req.RetryInitialBackoffMs, 500),
		RetryMaxBackoffMs:      orDefault(req.RetryMaxBackoffMs, 30000),
		RetryBackoffMultiplier: orDefaultFloat(req.RetryBackoffMultiplier, 2.0),
		DLQEnabled:             orDefaultBool(req.DLQEnabled, true),
		Enabled:                orDefaultBool(req.Enabled, true),
		CreatedAt:              now,
		UpdatedAt:              now,
	}
	if sub.Filter == nil {
		sub.Filter = map[string]string{}
	}

	if err := s.store.CreateSubscription(r.Context(), sub); err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "CONFLICT", "subscription with this name already exists", nil)
			return
		}
		s.logger.Error("create subscription", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create subscription", nil)
		return
	}

	if err := s.store.IncrConfigVersion(r.Context()); err != nil {
		s.logger.Error("incr config version", "error", err)
	}

	writeJSON(w, http.StatusCreated, map[string]any{"subscription": sub})
}

func (s *Server) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	topicID := r.URL.Query().Get("topic_id")
	subs, err := s.store.ListSubscriptions(r.Context(), topicID)
	if err != nil {
		s.logger.Error("list subscriptions", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list subscriptions", nil)
		return
	}
	if subs == nil {
		subs = []core.Subscription{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": subs})
}

func (s *Server) handleGetSubscription(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sub, err := s.store.GetSubscription(r.Context(), id)
	if err != nil {
		s.logger.Error("get subscription", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get subscription", nil)
		return
	}
	if sub == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "subscription not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscription": sub})
}

func (s *Server) handleUpdateSubscription(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var patch map[string]any
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body", nil)
		return
	}

	if errs := ValidateSubscriptionPatch(patch); len(errs) > 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "validation failed", errs)
		return
	}

	// Convert filter from map[string]any to map[string]string if present
	if v, ok := patch["filter"]; ok {
		if m, ok := v.(map[string]any); ok {
			strMap := make(map[string]string, len(m))
			for k, val := range m {
				strMap[k], _ = val.(string)
			}
			patch["filter"] = strMap
		}
	}

	sub, err := s.store.UpdateSubscription(r.Context(), id, patch)
	if err != nil {
		s.logger.Error("update subscription", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update subscription", nil)
		return
	}
	if sub == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "subscription not found", nil)
		return
	}

	if err := s.store.IncrConfigVersion(r.Context()); err != nil {
		s.logger.Error("incr config version", "error", err)
	}

	writeJSON(w, http.StatusOK, map[string]any{"subscription": sub})
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteSubscription(r.Context(), id); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "subscription not found", nil)
			return
		}
		s.logger.Error("delete subscription", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete subscription", nil)
		return
	}

	if err := s.store.IncrConfigVersion(r.Context()); err != nil {
		s.logger.Error("incr config version", "error", err)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetConfigVersion(w http.ResponseWriter, r *http.Request) {
	version, updatedAt, err := s.store.GetConfigVersion(r.Context())
	if err != nil {
		s.logger.Error("get config version", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get config version", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"config_version": version,
		"updated_at":     updatedAt.Format(time.RFC3339),
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, code string, message string, details map[string]string) {
	resp := map[string]any{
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

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func orDefault(p *int, def int) int {
	if p != nil {
		return *p
	}
	return def
}

func orDefaultFloat(p *float64, def float64) float64 {
	if p != nil {
		return *p
	}
	return def
}

func orDefaultBool(p *bool, def bool) bool {
	if p != nil {
		return *p
	}
	return def
}
