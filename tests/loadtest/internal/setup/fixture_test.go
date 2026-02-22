package setup

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// requestLog records HTTP requests for assertion.
type requestLog struct {
	mu       sync.Mutex
	requests []loggedRequest
}

type loggedRequest struct {
	Method string
	Path   string
	Body   string
}

func (rl *requestLog) record(method, path, body string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.requests = append(rl.requests, loggedRequest{Method: method, Path: path, Body: body})
}

func (rl *requestLog) all() []loggedRequest {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	out := make([]loggedRequest, len(rl.requests))
	copy(out, rl.requests)
	return out
}

func TestCreate(t *testing.T) {
	log := &requestLog{}

	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		log.record(r.Method, r.URL.Path, string(body))

		switch {
		case r.Method == "POST" && r.URL.Path == "/v1/admin/topics":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]any{
				"topic": map[string]any{"id": "topic-123", "name": "loadtest"},
			})

		case r.Method == "POST" && r.URL.Path == "/v1/admin/subscriptions":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			// Parse to get a unique ID per subscription
			var req map[string]any
			json.Unmarshal(body, &req)
			subName, _ := req["name"].(string)
			json.NewEncoder(w).Encode(map[string]any{
				"subscription": map[string]any{"id": "sub-id-" + subName},
			})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer admin.Close()

	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		log.record(r.Method, r.URL.Path, string(body))

		switch {
		case r.Method == "PUT" && r.URL.Path == "/config":
			w.WriteHeader(http.StatusOK)
		case r.Method == "DELETE" && r.URL.Path == "/events":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer receiver.Close()

	f := NewFixture(admin.URL, receiver.URL)
	err := f.Create("loadtest", 2, "grpc://localhost:50051", ReceiverConfig{
		Mode: "success",
	})
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}

	// Verify stored IDs
	if f.TopicID() != "topic-123" {
		t.Errorf("TopicID() = %q, want %q", f.TopicID(), "topic-123")
	}
	if len(f.SubscriptionIDs()) != 2 {
		t.Fatalf("SubscriptionIDs() length = %d, want 2", len(f.SubscriptionIDs()))
	}
	if f.SubscriptionIDs()[0] != "sub-id-sub-0" {
		t.Errorf("SubscriptionIDs()[0] = %q, want %q", f.SubscriptionIDs()[0], "sub-id-sub-0")
	}
	if f.SubscriptionIDs()[1] != "sub-id-sub-1" {
		t.Errorf("SubscriptionIDs()[1] = %q, want %q", f.SubscriptionIDs()[1], "sub-id-sub-1")
	}

	// Verify request order: topic, sub-0, sub-1, PUT /config, DELETE /events
	reqs := log.all()
	if len(reqs) != 5 {
		t.Fatalf("expected 5 requests, got %d: %+v", len(reqs), reqs)
	}

	expected := []loggedRequest{
		{Method: "POST", Path: "/v1/admin/topics"},
		{Method: "POST", Path: "/v1/admin/subscriptions"},
		{Method: "POST", Path: "/v1/admin/subscriptions"},
		{Method: "PUT", Path: "/config"},
		{Method: "DELETE", Path: "/events"},
	}
	for i, exp := range expected {
		if reqs[i].Method != exp.Method || reqs[i].Path != exp.Path {
			t.Errorf("request[%d] = %s %s, want %s %s", i, reqs[i].Method, reqs[i].Path, exp.Method, exp.Path)
		}
	}

	// Verify topic create body contains correct name and partition_count
	var topicBody map[string]any
	if err := json.Unmarshal([]byte(reqs[0].Body), &topicBody); err != nil {
		t.Fatalf("unmarshal topic body: %v", err)
	}
	if topicBody["name"] != "loadtest" {
		t.Errorf("topic name = %v, want %q", topicBody["name"], "loadtest")
	}
	if topicBody["partitions"] != float64(6) {
		t.Errorf("topic partitions = %v, want 6", topicBody["partitions"])
	}

	// Verify subscription create body has correct fields
	var subBody map[string]any
	if err := json.Unmarshal([]byte(reqs[1].Body), &subBody); err != nil {
		t.Fatalf("unmarshal subscription body: %v", err)
	}
	if subBody["topic_id"] != "topic-123" {
		t.Errorf("subscription topic_id = %v, want %q", subBody["topic_id"], "topic-123")
	}
	if subBody["target_endpoint"] != "grpc://localhost:50051" {
		t.Errorf("subscription target_endpoint = %v, want %q", subBody["target_endpoint"], "grpc://localhost:50051")
	}
}

func TestTeardown(t *testing.T) {
	log := &requestLog{}

	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.record(r.Method, r.URL.Path, "")

		if r.Method == "DELETE" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer admin.Close()

	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	f := NewFixture(admin.URL, receiver.URL)
	// Manually set IDs as if Create had been called
	f.topicID = "topic-abc"
	f.subscriptionIDs = []string{"sub-1", "sub-2"}

	if err := f.Teardown(); err != nil {
		t.Fatalf("Teardown() error: %v", err)
	}

	reqs := log.all()
	if len(reqs) != 3 {
		t.Fatalf("expected 3 delete requests, got %d: %+v", len(reqs), reqs)
	}

	// Subscriptions deleted before topic
	if reqs[0].Method != "DELETE" || reqs[0].Path != "/v1/admin/subscriptions/sub-1" {
		t.Errorf("request[0] = %s %s, want DELETE /v1/admin/subscriptions/sub-1", reqs[0].Method, reqs[0].Path)
	}
	if reqs[1].Method != "DELETE" || reqs[1].Path != "/v1/admin/subscriptions/sub-2" {
		t.Errorf("request[1] = %s %s, want DELETE /v1/admin/subscriptions/sub-2", reqs[1].Method, reqs[1].Path)
	}
	if reqs[2].Method != "DELETE" || reqs[2].Path != "/v1/admin/topics/topic-abc" {
		t.Errorf("request[2] = %s %s, want DELETE /v1/admin/topics/topic-abc", reqs[2].Method, reqs[2].Path)
	}

	// IDs should be cleared
	if f.TopicID() != "" {
		t.Errorf("TopicID() after teardown = %q, want empty", f.TopicID())
	}
	if len(f.SubscriptionIDs()) != 0 {
		t.Errorf("SubscriptionIDs() after teardown = %v, want empty", f.SubscriptionIDs())
	}
}

func TestReceiverEventCount(t *testing.T) {
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/events/count" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{"count": 42})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer receiver.Close()

	f := NewFixture("http://unused", receiver.URL)
	count, err := f.ReceiverEventCount()
	if err != nil {
		t.Fatalf("ReceiverEventCount() error: %v", err)
	}
	if count != 42 {
		t.Errorf("ReceiverEventCount() = %d, want 42", count)
	}
}

func TestReceiverEventCount_Error(t *testing.T) {
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("server error"))
	}))
	defer receiver.Close()

	f := NewFixture("http://unused", receiver.URL)
	_, err := f.ReceiverEventCount()
	if err == nil {
		t.Fatal("ReceiverEventCount() expected error for 500 status, got nil")
	}
}

func TestCreate_TopicError(t *testing.T) {
	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{"error": "CONFLICT"})
	}))
	defer admin.Close()

	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	f := NewFixture(admin.URL, receiver.URL)
	err := f.Create("loadtest", 1, "grpc://localhost:50051", ReceiverConfig{Mode: "success"})
	if err == nil {
		t.Fatal("Create() expected error when topic creation fails, got nil")
	}
}
