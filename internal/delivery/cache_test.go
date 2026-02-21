package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"pubsub-router/internal/core"
)

func TestSubscriptionCache_OnChange_FiresOnVersionBump(t *testing.T) {
	version := int64(0)
	subs := []core.Subscription{
		{
			ID:      "sub-1",
			Name:    "test-sub",
			TopicID: "topic-1",
			Enabled: true,
		},
	}
	topics := []core.Topic{
		{ID: "topic-1", Name: "test-topic"},
	}

	var mu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		v := version
		s := subs
		mu.Unlock()

		switch r.URL.Path {
		case "/v1/admin/config/version":
			json.NewEncoder(w).Encode(map[string]any{"config_version": v, "updated_at": "2025-01-01T00:00:00Z"})
		case "/v1/admin/subscriptions":
			json.NewEncoder(w).Encode(map[string]any{"subscriptions": s})
		case "/v1/admin/topics":
			json.NewEncoder(w).Encode(map[string]any{"topics": topics})
		}
	}))
	defer srv.Close()

	cache := NewSubscriptionCache(srv.URL, 50*time.Millisecond)

	var callbackMu sync.Mutex
	var lastAdded, lastRemoved []core.Subscription

	cache.Subscribe(func(added, removed, updated []core.Subscription) {
		callbackMu.Lock()
		defer callbackMu.Unlock()
		lastAdded = added
		lastRemoved = removed
		_ = updated
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Bump version to trigger initial load.
	mu.Lock()
	version = 1
	mu.Unlock()

	go cache.Start(ctx)

	// Wait for the first poll.
	time.Sleep(200 * time.Millisecond)

	callbackMu.Lock()
	addedCopy := lastAdded
	callbackMu.Unlock()

	if len(addedCopy) != 1 {
		t.Fatalf("expected 1 added subscription, got %d", len(addedCopy))
	}
	if addedCopy[0].ID != "sub-1" {
		t.Errorf("added[0].ID = %q, want %q", addedCopy[0].ID, "sub-1")
	}

	// Verify topic name resolution.
	name, ok := cache.TopicName("topic-1")
	if !ok {
		t.Error("TopicName: expected to find topic-1")
	}
	if name != "test-topic" {
		t.Errorf("TopicName: got %q, want %q", name, "test-topic")
	}

	// Remove the subscription and bump version.
	mu.Lock()
	subs = []core.Subscription{}
	version = 2
	mu.Unlock()

	time.Sleep(200 * time.Millisecond)

	callbackMu.Lock()
	removedCopy := lastRemoved
	callbackMu.Unlock()

	if len(removedCopy) != 1 {
		t.Fatalf("expected 1 removed subscription, got %d", len(removedCopy))
	}
	if removedCopy[0].ID != "sub-1" {
		t.Errorf("removed[0].ID = %q, want %q", removedCopy[0].ID, "sub-1")
	}
}

func TestDiffSubscriptions(t *testing.T) {
	sub1 := core.Subscription{ID: "s1", Enabled: true, TargetEndpoint: "grpc://a:50051"}
	sub1Updated := core.Subscription{ID: "s1", Enabled: false, TargetEndpoint: "grpc://a:50051"}
	sub2 := core.Subscription{ID: "s2", Enabled: true, TargetEndpoint: "grpc://b:50051"}

	old := map[string]core.Subscription{"s1": sub1}
	new := map[string]core.Subscription{"s1": sub1Updated, "s2": sub2}

	added, removed, updated := diffSubscriptions(old, new)

	if len(added) != 1 || added[0].ID != "s2" {
		t.Errorf("added: got %v, want [s2]", added)
	}
	if len(removed) != 0 {
		t.Errorf("removed: got %v, want []", removed)
	}
	if len(updated) != 1 || updated[0].ID != "s1" {
		t.Errorf("updated: got %v, want [s1]", updated)
	}
}

func TestMatchesFilter(t *testing.T) {
	tests := []struct {
		name       string
		attributes map[string]string
		filter     map[string]string
		want       bool
	}{
		{
			name:       "empty filter matches all",
			attributes: map[string]string{"env": "prod"},
			filter:     nil,
			want:       true,
		},
		{
			name:       "matching filter",
			attributes: map[string]string{"env": "prod", "region": "us-east-1"},
			filter:     map[string]string{"env": "prod"},
			want:       true,
		},
		{
			name:       "non-matching filter",
			attributes: map[string]string{"env": "staging"},
			filter:     map[string]string{"env": "prod"},
			want:       false,
		},
		{
			name:       "missing attribute key",
			attributes: map[string]string{"region": "us-east-1"},
			filter:     map[string]string{"env": "prod"},
			want:       false,
		},
		{
			name:       "all filter keys must match (AND logic)",
			attributes: map[string]string{"env": "prod"},
			filter:     map[string]string{"env": "prod", "region": "us-east-1"},
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchesFilter(tt.attributes, tt.filter)
			if got != tt.want {
				t.Errorf("matchesFilter() = %v, want %v", got, tt.want)
			}
		})
	}
}
