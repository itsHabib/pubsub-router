package fakereceiver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestHTTPServer(receiver *Receiver) *httptest.Server {
	httpSrv := NewHTTPServer(receiver)
	mux := http.NewServeMux()
	httpSrv.RegisterRoutes(mux)
	return httptest.NewServer(mux)
}

func TestHTTP_GetEvents_Empty(t *testing.T) {
	receiver := NewReceiver(NewEventStore())
	ts := newTestHTTPServer(receiver)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/events")
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Fatalf("status: got %d, want 200", resp.StatusCode)
	}

	var body struct {
		Events []ReceivedEvent `json:"events"`
	}
	json.NewDecoder(resp.Body).Decode(&body)
	if len(body.Events) != 0 {
		t.Errorf("expected 0 events, got %d", len(body.Events))
	}
}

func TestHTTP_GetEvents_WithData(t *testing.T) {
	store := NewEventStore()
	store.Record(ReceivedEvent{ID: "1", SubscriptionID: "sub-a", ReceivedAt: time.Now()})
	store.Record(ReceivedEvent{ID: "2", SubscriptionID: "sub-b", ReceivedAt: time.Now()})
	store.Record(ReceivedEvent{ID: "3", SubscriptionID: "sub-a", ReceivedAt: time.Now()})
	receiver := NewReceiver(store)
	ts := newTestHTTPServer(receiver)
	defer ts.Close()

	// All events
	resp, err := http.Get(ts.URL + "/events")
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	defer resp.Body.Close()
	var body struct {
		Events []ReceivedEvent `json:"events"`
	}
	json.NewDecoder(resp.Body).Decode(&body)
	if len(body.Events) != 3 {
		t.Errorf("expected 3 events, got %d", len(body.Events))
	}

	// Filter by subscription_id
	resp2, err := http.Get(ts.URL + "/events?subscription_id=sub-a")
	if err != nil {
		t.Fatalf("GET /events?subscription_id=sub-a: %v", err)
	}
	defer resp2.Body.Close()
	var body2 struct {
		Events []ReceivedEvent `json:"events"`
	}
	json.NewDecoder(resp2.Body).Decode(&body2)
	if len(body2.Events) != 2 {
		t.Errorf("expected 2 events for sub-a, got %d", len(body2.Events))
	}
}

func TestHTTP_GetEventsCount(t *testing.T) {
	store := NewEventStore()
	store.Record(ReceivedEvent{ID: "1"})
	store.Record(ReceivedEvent{ID: "2"})
	receiver := NewReceiver(store)
	ts := newTestHTTPServer(receiver)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/events/count")
	if err != nil {
		t.Fatalf("GET /events/count: %v", err)
	}
	defer resp.Body.Close()

	var body struct {
		Count int `json:"count"`
	}
	json.NewDecoder(resp.Body).Decode(&body)
	if body.Count != 2 {
		t.Errorf("expected count 2, got %d", body.Count)
	}
}

func TestHTTP_DeleteEvents(t *testing.T) {
	store := NewEventStore()
	store.Record(ReceivedEvent{ID: "1"})
	store.Record(ReceivedEvent{ID: "2"})
	receiver := NewReceiver(store)
	// Set fail_first_n so we can verify counter reset
	receiver.SetConfig(FailureConfig{Mode: ModeFailFirstN, FailCount: 5})
	receiver.requestCount.Store(3)

	ts := newTestHTTPServer(receiver)
	defer ts.Close()

	req, _ := http.NewRequest("DELETE", ts.URL+"/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE /events: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 204 {
		t.Fatalf("DELETE /events: got status %d, want 204", resp.StatusCode)
	}

	if store.Count() != 0 {
		t.Errorf("expected 0 events after reset, got %d", store.Count())
	}
	if receiver.requestCount.Load() != 0 {
		t.Errorf("expected request counter reset to 0, got %d", receiver.requestCount.Load())
	}
}

func TestHTTP_GetConfig(t *testing.T) {
	receiver := NewReceiver(NewEventStore())
	ts := newTestHTTPServer(receiver)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/config")
	if err != nil {
		t.Fatalf("GET /config: %v", err)
	}
	defer resp.Body.Close()

	var cfg FailureConfig
	json.NewDecoder(resp.Body).Decode(&cfg)
	if cfg.Mode != ModeSuccess {
		t.Errorf("expected mode success, got %s", cfg.Mode)
	}
	if cfg.FailCode != "UNAVAILABLE" {
		t.Errorf("expected fail_code UNAVAILABLE, got %s", cfg.FailCode)
	}
}

func TestHTTP_PutConfig(t *testing.T) {
	receiver := NewReceiver(NewEventStore())
	ts := newTestHTTPServer(receiver)
	defer ts.Close()

	body, _ := json.Marshal(FailureConfig{
		Mode:      ModeFailFirstN,
		FailCount: 3,
		FailCode:  "INTERNAL",
	})
	req, _ := http.NewRequest("PUT", ts.URL+"/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT /config: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Fatalf("PUT /config: got status %d, want 200", resp.StatusCode)
	}

	cfg := receiver.GetConfig()
	if cfg.Mode != ModeFailFirstN {
		t.Errorf("mode: got %s, want fail_first_n", cfg.Mode)
	}
	if cfg.FailCount != 3 {
		t.Errorf("fail_count: got %d, want 3", cfg.FailCount)
	}
	if cfg.FailCode != "INTERNAL" {
		t.Errorf("fail_code: got %s, want INTERNAL", cfg.FailCode)
	}
}


func TestHTTP_Healthz(t *testing.T) {
	receiver := NewReceiver(NewEventStore())
	ts := newTestHTTPServer(receiver)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Fatalf("healthz: got %d, want 200", resp.StatusCode)
	}

	var body map[string]string
	json.NewDecoder(resp.Body).Decode(&body)
	if body["status"] != "ok" {
		t.Errorf("expected status ok, got %s", body["status"])
	}
}

func TestHTTP_Metrics(t *testing.T) {
	receiver := NewReceiver(NewEventStore())
	ts := newTestHTTPServer(receiver)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Fatalf("metrics: got %d, want 200", resp.StatusCode)
	}
}
