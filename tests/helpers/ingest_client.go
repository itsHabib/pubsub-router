package helpers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// IngestClient is a typed HTTP client for the Ingest API.
type IngestClient struct {
	BaseURL string
	client  *http.Client
}

// NewIngestClient creates an IngestClient pointing at the given base URL.
func NewIngestClient(baseURL string) *IngestClient {
	return &IngestClient{BaseURL: baseURL, client: &http.Client{}}
}

// Event represents an event envelope to publish.
type Event struct {
	ID          string            `json:"id,omitempty"`
	Type        string            `json:"type"`
	Source      string            `json:"source"`
	Subject     string            `json:"subject,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
	Payload     []byte            `json:"payload,omitempty"`
	ContentType string            `json:"content_type,omitempty"`
}

// PublishResult holds the response from a successful publish.
type PublishResult struct {
	ID        string `json:"id"`
	Topic     string `json:"topic"`
	Partition int    `json:"partition"`
	Offset    int64  `json:"offset"`
}

// Publish publishes an event to the given topic.
func (c *IngestClient) Publish(topic string, event Event) (*PublishResult, error) {
	body, _ := json.Marshal(event)
	url := fmt.Sprintf("%s/v1/events?topic=%s", c.BaseURL, topic)
	resp, err := c.client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("publish: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("publish to %q: status %d", topic, resp.StatusCode)
	}

	var result PublishResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode publish response: %w", err)
	}
	return &result, nil
}

// PublishRaw publishes an event and returns the raw HTTP status code.
// Useful for testing error cases (400, 404, 413).
func (c *IngestClient) PublishRaw(topic string, event Event) (int, error) {
	body, _ := json.Marshal(event)
	url := fmt.Sprintf("%s/v1/events?topic=%s", c.BaseURL, topic)
	resp, err := c.client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("publish raw: %w", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}
