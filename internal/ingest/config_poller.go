package ingest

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

// TopicCache maintains an in-memory cache of topics, refreshed by polling the admin service.
type TopicCache struct {
	adminURL     string
	pollInterval time.Duration
	httpClient   *http.Client

	mu      sync.RWMutex
	topics  map[string]core.Topic // keyed by topic name
	version int64
}

// NewTopicCache creates a new TopicCache that polls the given admin service URL.
func NewTopicCache(adminURL string, pollInterval time.Duration) *TopicCache {
	return &TopicCache{
		adminURL:     adminURL,
		pollInterval: pollInterval,
		httpClient:   &http.Client{Timeout: 5 * time.Second},
		topics:       make(map[string]core.Topic),
	}
}

// HasTopic returns true if the topic name exists in the cache.
func (tc *TopicCache) HasTopic(name string) bool {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	_, ok := tc.topics[name]
	return ok
}

// Start begins the polling loop in a background goroutine. It blocks until ctx is cancelled.
func (tc *TopicCache) Start(ctx context.Context) {
	// Do an initial fetch
	tc.poll()

	ticker := time.NewTicker(tc.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tc.poll()
		}
	}
}

func (tc *TopicCache) poll() {
	newVersion, err := tc.fetchConfigVersion()
	if err != nil {
		slog.Warn("failed to fetch config version from admin service", slog.String("error", err.Error()))
		return
	}

	tc.mu.RLock()
	currentVersion := tc.version
	tc.mu.RUnlock()

	if newVersion <= currentVersion {
		return
	}

	topics, err := tc.fetchTopics()
	if err != nil {
		slog.Warn("failed to fetch topics from admin service", slog.String("error", err.Error()))
		return
	}

	topicMap := make(map[string]core.Topic, len(topics))
	for _, t := range topics {
		topicMap[t.Name] = t
	}

	tc.mu.Lock()
	tc.topics = topicMap
	tc.version = newVersion
	tc.mu.Unlock()

	slog.Info("topic cache updated", slog.Int64("version", newVersion), slog.Int("topic_count", len(topicMap)))
}

type configVersionResponse struct {
	ConfigVersion int64  `json:"config_version"`
	UpdatedAt     string `json:"updated_at"`
}

func (tc *TopicCache) fetchConfigVersion() (int64, error) {
	resp, err := tc.httpClient.Get(tc.adminURL + "/v1/admin/config/version")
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

type topicsResponse struct {
	Topics []core.Topic `json:"topics"`
}

func (tc *TopicCache) fetchTopics() ([]core.Topic, error) {
	resp, err := tc.httpClient.Get(tc.adminURL + "/v1/admin/topics")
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
