package admin

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func setupTestServer(t *testing.T) (*Server, *http.ServeMux) {
	t.Helper()
	store := newTestStore(t)
	registry := prometheus.NewRegistry()
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	srv := NewServer(store, nil, registry, logger)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	return srv, mux
}

func TestHandler_CreateTopic_Valid(t *testing.T) {
	_, mux := setupTestServer(t)

	body := `{"name":"test-topic","partitions":3,"retention_hours":24}`
	req := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	topic := resp["topic"].(map[string]any)
	if topic["name"] != "test-topic" {
		t.Errorf("expected name test-topic, got %v", topic["name"])
	}
	if int(topic["partitions"].(float64)) != 3 {
		t.Errorf("expected partitions 3, got %v", topic["partitions"])
	}
}

func TestHandler_CreateTopic_Defaults(t *testing.T) {
	_, mux := setupTestServer(t)

	body := `{"name":"default-topic"}`
	req := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	topic := resp["topic"].(map[string]any)
	if int(topic["partitions"].(float64)) != 6 {
		t.Errorf("expected default partitions 6, got %v", topic["partitions"])
	}
	if int(topic["retention_hours"].(float64)) != 168 {
		t.Errorf("expected default retention_hours 168, got %v", topic["retention_hours"])
	}
}

func TestHandler_CreateTopic_Duplicate(t *testing.T) {
	_, mux := setupTestServer(t)

	body := `{"name":"dup-topic"}`
	req := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}

	req = httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(body))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandler_CreateTopic_InvalidName(t *testing.T) {
	_, mux := setupTestServer(t)

	body := `{"name":"AB"}`
	req := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandler_ListTopics(t *testing.T) {
	_, mux := setupTestServer(t)

	req := httptest.NewRequest("GET", "/v1/admin/topics", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	topics := resp["topics"].([]any)
	if len(topics) != 0 {
		t.Errorf("expected 0 topics, got %d", len(topics))
	}
}

func TestHandler_GetTopic_NotFound(t *testing.T) {
	_, mux := setupTestServer(t)

	req := httptest.NewRequest("GET", "/v1/admin/topics/nonexistent", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestHandler_DeleteTopic_WithSubscriptions(t *testing.T) {
	_, mux := setupTestServer(t)

	// Create topic
	body := `{"name":"del-topic"}`
	req := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var topicResp map[string]any
	json.Unmarshal(w.Body.Bytes(), &topicResp)
	topicID := topicResp["topic"].(map[string]any)["id"].(string)

	// Create subscription
	subBody, _ := json.Marshal(map[string]any{
		"name":            "test-sub",
		"topic_id":        topicID,
		"target_endpoint": "grpc://svc:50051",
		"target_method":   "pkg.Svc/Method",
	})
	req = httptest.NewRequest("POST", "/v1/admin/subscriptions", bytes.NewBuffer(subBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 for subscription, got %d: %s", w.Code, w.Body.String())
	}

	// Try to delete topic
	req = httptest.NewRequest("DELETE", "/v1/admin/topics/"+topicID, nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandler_CreateSubscription_Valid(t *testing.T) {
	_, mux := setupTestServer(t)

	// Create topic first
	body := `{"name":"sub-topic"}`
	req := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var topicResp map[string]any
	json.Unmarshal(w.Body.Bytes(), &topicResp)
	topicID := topicResp["topic"].(map[string]any)["id"].(string)

	subBody, _ := json.Marshal(map[string]any{
		"name":            "my-subscription",
		"topic_id":        topicID,
		"target_endpoint": "grpc://billing:50051",
		"target_method":   "target.v1.EventReceiver/ReceiveEvent",
		"filter":          map[string]string{"env": "prod"},
	})
	req = httptest.NewRequest("POST", "/v1/admin/subscriptions", bytes.NewBuffer(subBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	sub := resp["subscription"].(map[string]any)
	if sub["name"] != "my-subscription" {
		t.Errorf("expected name my-subscription, got %v", sub["name"])
	}
	if int(sub["retry_max_attempts"].(float64)) != 5 {
		t.Errorf("expected default retry_max_attempts 5, got %v", sub["retry_max_attempts"])
	}
}

func TestHandler_CreateSubscription_BadTopicID(t *testing.T) {
	_, mux := setupTestServer(t)

	subBody, _ := json.Marshal(map[string]any{
		"name":            "orphan-sub",
		"topic_id":        "nonexistent-topic-id",
		"target_endpoint": "grpc://svc:50051",
		"target_method":   "pkg.Svc/Method",
	})
	req := httptest.NewRequest("POST", "/v1/admin/subscriptions", bytes.NewBuffer(subBody))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandler_PatchSubscription_EnableDisable(t *testing.T) {
	_, mux := setupTestServer(t)

	// Create topic
	req := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(`{"name":"patch-topic"}`))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var topicResp map[string]any
	json.Unmarshal(w.Body.Bytes(), &topicResp)
	topicID := topicResp["topic"].(map[string]any)["id"].(string)

	// Create subscription
	subBody, _ := json.Marshal(map[string]any{
		"name":            "patch-sub",
		"topic_id":        topicID,
		"target_endpoint": "grpc://svc:50051",
		"target_method":   "pkg.Svc/Method",
	})
	req = httptest.NewRequest("POST", "/v1/admin/subscriptions", bytes.NewBuffer(subBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var subResp map[string]any
	json.Unmarshal(w.Body.Bytes(), &subResp)
	subID := subResp["subscription"].(map[string]any)["id"].(string)

	// Disable
	patchBody := `{"enabled": false}`
	req = httptest.NewRequest("PATCH", "/v1/admin/subscriptions/"+subID, bytes.NewBufferString(patchBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var patchResp map[string]any
	json.Unmarshal(w.Body.Bytes(), &patchResp)
	sub := patchResp["subscription"].(map[string]any)
	if sub["enabled"].(bool) {
		t.Error("expected enabled=false after patch")
	}

	// Re-enable
	patchBody = `{"enabled": true}`
	req = httptest.NewRequest("PATCH", "/v1/admin/subscriptions/"+subID, bytes.NewBufferString(patchBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	json.Unmarshal(w.Body.Bytes(), &patchResp)
	sub = patchResp["subscription"].(map[string]any)
	if !sub["enabled"].(bool) {
		t.Error("expected enabled=true after re-enable")
	}
}

func TestHandler_PatchSubscription_ImmutableField(t *testing.T) {
	_, mux := setupTestServer(t)

	// Create topic + subscription
	req := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(`{"name":"immut-topic"}`))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var topicResp map[string]any
	json.Unmarshal(w.Body.Bytes(), &topicResp)
	topicID := topicResp["topic"].(map[string]any)["id"].(string)

	subBody, _ := json.Marshal(map[string]any{
		"name":            "immut-sub",
		"topic_id":        topicID,
		"target_endpoint": "grpc://svc:50051",
		"target_method":   "pkg.Svc/Method",
	})
	req = httptest.NewRequest("POST", "/v1/admin/subscriptions", bytes.NewBuffer(subBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var subResp map[string]any
	json.Unmarshal(w.Body.Bytes(), &subResp)
	subID := subResp["subscription"].(map[string]any)["id"].(string)

	// Try to change name
	patchBody := `{"name": "new-name"}`
	req = httptest.NewRequest("PATCH", "/v1/admin/subscriptions/"+subID, bytes.NewBufferString(patchBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandler_ConfigVersion(t *testing.T) {
	_, mux := setupTestServer(t)

	// Get initial version
	req := httptest.NewRequest("GET", "/v1/admin/config/version", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	v0 := int64(resp["config_version"].(float64))

	// Create topic (should increment)
	topicReq := httptest.NewRequest("POST", "/v1/admin/topics", bytes.NewBufferString(`{"name":"ver-topic"}`))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, topicReq)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}

	// Check version incremented
	req = httptest.NewRequest("GET", "/v1/admin/config/version", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	json.Unmarshal(w.Body.Bytes(), &resp)
	v1 := int64(resp["config_version"].(float64))
	if v1 != v0+1 {
		t.Errorf("expected config_version %d, got %d", v0+1, v1)
	}
}

func TestHandler_Healthz(t *testing.T) {
	_, mux := setupTestServer(t)

	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}
