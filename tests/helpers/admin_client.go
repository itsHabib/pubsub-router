package helpers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// AdminClient is a typed HTTP client for the Admin API.
type AdminClient struct {
	BaseURL string
	client  *http.Client
}

// NewAdminClient creates an AdminClient pointing at the given base URL.
func NewAdminClient(baseURL string) *AdminClient {
	return &AdminClient{BaseURL: baseURL, client: &http.Client{}}
}

// Topic represents an admin topic resource.
type Topic struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Partitions     int    `json:"partitions"`
	RetentionHours int    `json:"retention_hours"`
	CreatedAt      string `json:"created_at"`
}

// Subscription represents an admin subscription resource.
type Subscription struct {
	ID                     string            `json:"id"`
	Name                   string            `json:"name"`
	TopicID                string            `json:"topic_id"`
	Filter                 map[string]string `json:"filter"`
	TargetEndpoint         string            `json:"target_endpoint"`
	TargetMethod           string            `json:"target_method"`
	RetryMaxAttempts       int               `json:"retry_max_attempts"`
	RetryInitialBackoffMs  int               `json:"retry_initial_backoff_ms"`
	RetryMaxBackoffMs      int               `json:"retry_max_backoff_ms"`
	RetryBackoffMultiplier float64           `json:"retry_backoff_multiplier"`
	DlqEnabled             bool              `json:"dlq_enabled"`
	Enabled                bool              `json:"enabled"`
	CreatedAt              string            `json:"created_at"`
	UpdatedAt              string            `json:"updated_at"`
}

// SubOpts holds options for creating a subscription.
type SubOpts struct {
	Name                   string            `json:"name"`
	TopicID                string            `json:"topic_id"`
	Filter                 map[string]string `json:"filter,omitempty"`
	TargetEndpoint         string            `json:"target_endpoint"`
	TargetMethod           string            `json:"target_method"`
	RetryMaxAttempts       int               `json:"retry_max_attempts,omitempty"`
	RetryInitialBackoffMs  int               `json:"retry_initial_backoff_ms,omitempty"`
	RetryMaxBackoffMs      int               `json:"retry_max_backoff_ms,omitempty"`
	RetryBackoffMultiplier float64           `json:"retry_backoff_multiplier,omitempty"`
	DlqEnabled             *bool             `json:"dlq_enabled,omitempty"`
	Enabled                *bool             `json:"enabled,omitempty"`
}

// CreateTopic creates a topic via the Admin API.
func (c *AdminClient) CreateTopic(name string) (*Topic, error) {
	body, _ := json.Marshal(map[string]string{"name": name})
	resp, err := c.client.Post(c.BaseURL+"/v1/admin/topics", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create topic: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("create topic %q: status %d", name, resp.StatusCode)
	}

	var result struct {
		Topic Topic `json:"topic"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode create topic response: %w", err)
	}
	return &result.Topic, nil
}

// DeleteTopic deletes a topic by ID.
func (c *AdminClient) DeleteTopic(id string) error {
	req, _ := http.NewRequest("DELETE", c.BaseURL+"/v1/admin/topics/"+id, nil)
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("delete topic: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("delete topic %q: status %d", id, resp.StatusCode)
	}
	return nil
}

// CreateSubscription creates a subscription via the Admin API.
func (c *AdminClient) CreateSubscription(opts SubOpts) (*Subscription, error) {
	body, _ := json.Marshal(opts)
	resp, err := c.client.Post(c.BaseURL+"/v1/admin/subscriptions", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create subscription: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("create subscription %q: status %d", opts.Name, resp.StatusCode)
	}

	var result struct {
		Subscription Subscription `json:"subscription"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode create subscription response: %w", err)
	}
	return &result.Subscription, nil
}

// PatchSubscription partially updates a subscription.
func (c *AdminClient) PatchSubscription(id string, patch map[string]any) (*Subscription, error) {
	body, _ := json.Marshal(patch)
	req, _ := http.NewRequest("PATCH", c.BaseURL+"/v1/admin/subscriptions/"+id, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("patch subscription: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("patch subscription %q: status %d", id, resp.StatusCode)
	}

	var result struct {
		Subscription Subscription `json:"subscription"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode patch subscription response: %w", err)
	}
	return &result.Subscription, nil
}

// DeleteSubscription deletes a subscription by ID.
func (c *AdminClient) DeleteSubscription(id string) error {
	req, _ := http.NewRequest("DELETE", c.BaseURL+"/v1/admin/subscriptions/"+id, nil)
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("delete subscription: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("delete subscription %q: status %d", id, resp.StatusCode)
	}
	return nil
}
