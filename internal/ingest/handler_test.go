package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pubsub-router/internal/core"
	"pubsub-router/internal/metrics"
)

// mockProducer implements EventProducer for testing.
type mockProducer struct {
	partition int32
	offset    int64
	err       error
	lastTopic string
	lastEnv   *core.EventEnvelope
}

func (m *mockProducer) Publish(ctx context.Context, topic string, envelope *core.EventEnvelope) (int32, int64, error) {
	m.lastTopic = topic
	m.lastEnv = envelope
	return m.partition, m.offset, m.err
}

func (m *mockProducer) Close() {}

// mockTopicCache creates a TopicCache with pre-loaded topics.
func newTestTopicCache(topics ...string) *TopicCache {
	tc := &TopicCache{
		topics: make(map[string]core.Topic),
	}
	for _, name := range topics {
		tc.topics[name] = core.Topic{Name: name}
	}
	return tc
}

func newTestServer(producer EventProducer, cache *TopicCache) (*Server, *http.ServeMux) {
	registry := metrics.NewRegistry()
	srv := NewServer(producer, cache, registry)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	return srv, mux
}

func TestHandlePublish_Success(t *testing.T) {
	producer := &mockProducer{partition: 3, offset: 42}
	cache := newTestTopicCache("orders")
	_, mux := newTestServer(producer, cache)

	body := `{"type":"order.created","source":"orders-service","subject":"ord-123"}`
	req := httptest.NewRequest("POST", "/v1/events?topic=orders", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)

	if resp["topic"] != "orders" {
		t.Errorf("expected topic 'orders', got %v", resp["topic"])
	}
	if resp["partition"] != float64(3) {
		t.Errorf("expected partition 3, got %v", resp["partition"])
	}
	if resp["offset"] != float64(42) {
		t.Errorf("expected offset 42, got %v", resp["offset"])
	}
	if resp["id"] == nil || resp["id"] == "" {
		t.Error("expected non-empty id")
	}

	// Verify producer was called with correct topic
	if producer.lastTopic != "orders" {
		t.Errorf("expected producer topic 'orders', got %q", producer.lastTopic)
	}
}

func TestHandlePublish_TopicFromHeader(t *testing.T) {
	producer := &mockProducer{partition: 0, offset: 0}
	cache := newTestTopicCache("events")
	_, mux := newTestServer(producer, cache)

	body := `{"type":"test.event","source":"test-service"}`
	req := httptest.NewRequest("POST", "/v1/events", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-PubSub-Topic", "events")
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlePublish_QueryParamTakesPrecedence(t *testing.T) {
	producer := &mockProducer{partition: 0, offset: 0}
	cache := newTestTopicCache("orders", "events")
	_, mux := newTestServer(producer, cache)

	body := `{"type":"test.event","source":"test-service"}`
	req := httptest.NewRequest("POST", "/v1/events?topic=orders", strings.NewReader(body))
	req.Header.Set("X-PubSub-Topic", "events")
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if producer.lastTopic != "orders" {
		t.Errorf("expected query param topic 'orders' to take precedence, got %q", producer.lastTopic)
	}
}

func TestHandlePublish_MissingType(t *testing.T) {
	producer := &mockProducer{}
	cache := newTestTopicCache("orders")
	_, mux := newTestServer(producer, cache)

	body := `{"source":"orders-service"}`
	req := httptest.NewRequest("POST", "/v1/events?topic=orders", strings.NewReader(body))
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["error"] != "VALIDATION_ERROR" {
		t.Errorf("expected VALIDATION_ERROR, got %v", resp["error"])
	}
}

func TestHandlePublish_UnknownTopic(t *testing.T) {
	producer := &mockProducer{}
	cache := newTestTopicCache("orders")
	_, mux := newTestServer(producer, cache)

	body := `{"type":"test.event","source":"test-service"}`
	req := httptest.NewRequest("POST", "/v1/events?topic=unknown", strings.NewReader(body))
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["error"] != "NOT_FOUND" {
		t.Errorf("expected NOT_FOUND, got %v", resp["error"])
	}
}

func TestHandlePublish_OversizedPayload(t *testing.T) {
	producer := &mockProducer{}
	cache := newTestTopicCache("orders")
	_, mux := newTestServer(producer, cache)

	// Create a payload larger than 1 MB
	bigPayload := make([]byte, core.MaxPayloadSize+1)
	envelope := core.EventEnvelope{
		Type:    "test.event",
		Source:  "test-service",
		Payload: bigPayload,
	}
	body, _ := json.Marshal(envelope)

	req := httptest.NewRequest("POST", "/v1/events?topic=orders", bytes.NewReader(body))
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlePublish_KafkaError(t *testing.T) {
	producer := &mockProducer{err: fmt.Errorf("broker unavailable")}
	cache := newTestTopicCache("orders")
	_, mux := newTestServer(producer, cache)

	body := `{"type":"test.event","source":"test-service"}`
	req := httptest.NewRequest("POST", "/v1/events?topic=orders", strings.NewReader(body))
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["error"] != "SERVICE_UNAVAILABLE" {
		t.Errorf("expected SERVICE_UNAVAILABLE, got %v", resp["error"])
	}

	if w.Header().Get("Retry-After") != "5" {
		t.Errorf("expected Retry-After: 5 header")
	}
}

func TestHandlePublish_AutoFillIDAndTime(t *testing.T) {
	producer := &mockProducer{partition: 0, offset: 0}
	cache := newTestTopicCache("orders")
	_, mux := newTestServer(producer, cache)

	body := `{"type":"test.event","source":"test-service"}`
	req := httptest.NewRequest("POST", "/v1/events?topic=orders", strings.NewReader(body))
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// Check that the producer received an envelope with auto-filled ID and Time
	if producer.lastEnv == nil {
		t.Fatal("expected producer to receive an envelope")
	}
	if producer.lastEnv.ID == "" {
		t.Error("expected auto-filled ID")
	}
	if producer.lastEnv.Time.IsZero() {
		t.Error("expected auto-filled Time")
	}
}

func TestHandlePublish_MissingTopic(t *testing.T) {
	producer := &mockProducer{}
	cache := newTestTopicCache("orders")
	_, mux := newTestServer(producer, cache)

	body := `{"type":"test.event","source":"test-service"}`
	req := httptest.NewRequest("POST", "/v1/events", strings.NewReader(body))
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandlePublish_InvalidJSON(t *testing.T) {
	producer := &mockProducer{}
	cache := newTestTopicCache("orders")
	_, mux := newTestServer(producer, cache)

	req := httptest.NewRequest("POST", "/v1/events?topic=orders", strings.NewReader("not json"))
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandleHealthz(t *testing.T) {
	producer := &mockProducer{}
	cache := newTestTopicCache()
	_, mux := newTestServer(producer, cache)

	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp map[string]string
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["status"] != "ok" {
		t.Errorf("expected status 'ok', got %v", resp["status"])
	}
}
