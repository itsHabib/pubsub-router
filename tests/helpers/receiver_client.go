package helpers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	fakereceiver "pubsub-router/tests/fake-receiver"
)

// ReceiverClient is a typed HTTP client for the fake receiver's inspection API.
type ReceiverClient struct {
	BaseURL string
	client  *http.Client
}

// NewReceiverClient creates a ReceiverClient pointing at the fake receiver HTTP port.
func NewReceiverClient(baseURL string) *ReceiverClient {
	return &ReceiverClient{BaseURL: baseURL, client: &http.Client{}}
}

// ClearEvents resets all recorded events and failure counters.
func (c *ReceiverClient) ClearEvents() error {
	req, _ := http.NewRequest("DELETE", c.BaseURL+"/events", nil)
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("clear events: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("clear events: status %d", resp.StatusCode)
	}
	return nil
}

// SetConfig sets the fake receiver's failure configuration.
func (c *ReceiverClient) SetConfig(cfg fakereceiver.FailureConfig) error {
	body, _ := json.Marshal(cfg)
	req, _ := http.NewRequest("PUT", c.BaseURL+"/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("set config: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("set config: status %d", resp.StatusCode)
	}
	return nil
}

// GetEvents returns all recorded events, optionally filtered by subscription ID.
func (c *ReceiverClient) GetEvents(subscriptionID string) ([]fakereceiver.ReceivedEvent, error) {
	url := c.BaseURL + "/events"
	if subscriptionID != "" {
		url += "?subscription_id=" + subscriptionID
	}
	resp, err := c.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("get events: %w", err)
	}
	defer resp.Body.Close()

	var body struct {
		Events []fakereceiver.ReceivedEvent `json:"events"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode events: %w", err)
	}
	return body.Events, nil
}

// WaitForEvents polls the fake receiver until at least count events are recorded
// for the given subscription, or the timeout expires.
func (c *ReceiverClient) WaitForEvents(subscriptionID string, count int, timeout time.Duration) ([]fakereceiver.ReceivedEvent, error) {
	deadline := time.Now().Add(timeout)
	interval := 500 * time.Millisecond

	for {
		events, err := c.GetEvents(subscriptionID)
		if err != nil {
			return nil, err
		}
		if len(events) >= count {
			return events, nil
		}
		if time.Now().After(deadline) {
			return events, fmt.Errorf("timeout waiting for %d events (got %d) for subscription %q", count, len(events), subscriptionID)
		}
		time.Sleep(interval)
	}
}

// GetEventCount returns the total recorded event count.
func (c *ReceiverClient) GetEventCount() (int, error) {
	resp, err := c.client.Get(c.BaseURL + "/events/count")
	if err != nil {
		return 0, fmt.Errorf("get event count: %w", err)
	}
	defer resp.Body.Close()

	var body struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, fmt.Errorf("decode event count: %w", err)
	}
	return body.Count, nil
}
