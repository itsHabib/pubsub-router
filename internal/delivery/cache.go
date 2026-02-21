package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"pubsub-router/internal/core"
)

// SubscriptionCache maintains an in-memory cache of subscriptions and topic names,
// refreshed by polling the admin service. It mirrors the TopicCache pattern from ingest.
type SubscriptionCache struct {
	adminURL     string
	pollInterval time.Duration
	httpClient   *http.Client

	mu            sync.RWMutex
	subscriptions map[string]core.Subscription // keyed by subscription ID
	topicNames    map[string]string             // keyed by topic ID → topic name
	version       int64

	onChange func(added, removed, updated []core.Subscription)
}

// NewSubscriptionCache creates a cache that polls the admin service at the given URL.
func NewSubscriptionCache(adminURL string, pollInterval time.Duration) *SubscriptionCache {
	return &SubscriptionCache{
		adminURL:      adminURL,
		pollInterval:  pollInterval,
		httpClient:    &http.Client{Timeout: 5 * time.Second},
		subscriptions: make(map[string]core.Subscription),
		topicNames:    make(map[string]string),
	}
}

// Subscribe registers a callback that fires whenever subscriptions change.
// The callback receives slices of added, removed, and updated subscriptions.
// Only one callback is supported; calling Subscribe again replaces it.
func (sc *SubscriptionCache) Subscribe(onChange func(added, removed, updated []core.Subscription)) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	sc.onChange = onChange
}

// Start begins the polling loop. It performs an initial fetch immediately,
// then polls every pollInterval. Blocks until ctx is cancelled.
func (sc *SubscriptionCache) Start(ctx context.Context) {
	sc.poll()

	ticker := time.NewTicker(sc.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sc.poll()
		}
	}
}

// All returns a snapshot of all current subscriptions.
func (sc *SubscriptionCache) All() []core.Subscription {
	sc.mu.RLock()
	defer sc.mu.RUnlock()
	out := make([]core.Subscription, 0, len(sc.subscriptions))
	for _, s := range sc.subscriptions {
		out = append(out, s)
	}
	return out
}

// TopicName resolves a topic ID to its Kafka topic name.
func (sc *SubscriptionCache) TopicName(topicID string) (string, bool) {
	sc.mu.RLock()
	defer sc.mu.RUnlock()
	name, ok := sc.topicNames[topicID]
	return name, ok
}

func (sc *SubscriptionCache) poll() {
	newVersion, err := sc.fetchConfigVersion()
	if err != nil {
		slog.Warn("delivery: failed to fetch config version", slog.String("error", err.Error()))
		return
	}

	sc.mu.RLock()
	currentVersion := sc.version
	sc.mu.RUnlock()

	if newVersion <= currentVersion {
		return
	}

	subs, err := sc.fetchSubscriptions()
	if err != nil {
		slog.Warn("delivery: failed to fetch subscriptions", slog.String("error", err.Error()))
		return
	}

	topics, err := sc.fetchTopics()
	if err != nil {
		slog.Warn("delivery: failed to fetch topics", slog.String("error", err.Error()))
		// Continue with existing topic map.
	}

	newMap := make(map[string]core.Subscription, len(subs))
	for _, s := range subs {
		newMap[s.ID] = s
	}

	newTopicNames := make(map[string]string, len(topics))
	for _, t := range topics {
		newTopicNames[t.ID] = t.Name
	}

	sc.mu.Lock()
	oldMap := sc.subscriptions
	sc.subscriptions = newMap
	if len(newTopicNames) > 0 {
		sc.topicNames = newTopicNames
	}
	sc.version = newVersion
	onChange := sc.onChange
	sc.mu.Unlock()

	slog.Info("delivery: subscription cache updated",
		slog.Int64("version", newVersion),
		slog.Int("count", len(newMap)))

	if onChange != nil {
		added, removed, updated := diffSubscriptions(oldMap, newMap)
		if len(added)+len(removed)+len(updated) > 0 {
			onChange(added, removed, updated)
		}
	}
}

// diffSubscriptions computes the diff between old and new subscription maps.
func diffSubscriptions(old, new map[string]core.Subscription) (added, removed, updated []core.Subscription) {
	for id, ns := range new {
		if os, exists := old[id]; !exists {
			added = append(added, ns)
		} else if subscriptionChanged(os, ns) {
			updated = append(updated, ns)
		}
	}
	for id, os := range old {
		if _, exists := new[id]; !exists {
			removed = append(removed, os)
		}
	}
	return
}

// subscriptionChanged returns true if any delivery-relevant field has changed.
func subscriptionChanged(a, b core.Subscription) bool {
	if a.Enabled != b.Enabled {
		return true
	}
	if a.TargetEndpoint != b.TargetEndpoint {
		return true
	}
	if a.TargetMethod != b.TargetMethod {
		return true
	}
	if a.RetryMaxAttempts != b.RetryMaxAttempts {
		return true
	}
	if a.RetryInitialBackoffMs != b.RetryInitialBackoffMs {
		return true
	}
	if a.RetryMaxBackoffMs != b.RetryMaxBackoffMs {
		return true
	}
	if a.RetryBackoffMultiplier != b.RetryBackoffMultiplier {
		return true
	}
	if a.DLQEnabled != b.DLQEnabled {
		return true
	}
	if !filterEqual(a.Filter, b.Filter) {
		return true
	}
	return false
}

func filterEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

type configVersionResponse struct {
	ConfigVersion int64  `json:"config_version"`
	UpdatedAt     string `json:"updated_at"`
}

func (sc *SubscriptionCache) fetchConfigVersion() (int64, error) {
	resp, err := sc.httpClient.Get(sc.adminURL + "/v1/admin/config/version")
	if err != nil {
		return 0, fmt.Errorf("GET config/version: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("GET config/version returned status %d", resp.StatusCode)
	}

	var result configVersionResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, fmt.Errorf("decoding config version: %w", err)
	}
	return result.ConfigVersion, nil
}

type subscriptionsResponse struct {
	Subscriptions []core.Subscription `json:"subscriptions"`
}

func (sc *SubscriptionCache) fetchSubscriptions() ([]core.Subscription, error) {
	resp, err := sc.httpClient.Get(sc.adminURL + "/v1/admin/subscriptions")
	if err != nil {
		return nil, fmt.Errorf("GET subscriptions: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET subscriptions returned status %d", resp.StatusCode)
	}

	var result subscriptionsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding subscriptions: %w", err)
	}
	return result.Subscriptions, nil
}

type topicsResponse struct {
	Topics []core.Topic `json:"topics"`
}

func (sc *SubscriptionCache) fetchTopics() ([]core.Topic, error) {
	resp, err := sc.httpClient.Get(sc.adminURL + "/v1/admin/topics")
	if err != nil {
		return nil, fmt.Errorf("GET topics: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET topics returned status %d", resp.StatusCode)
	}

	var result topicsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding topics: %w", err)
	}
	return result.Topics, nil
}
