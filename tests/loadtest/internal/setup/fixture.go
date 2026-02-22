package setup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// ReceiverConfig controls fake-receiver behaviour.
type ReceiverConfig struct {
	Mode      string `json:"mode"`       // "success" | "fail_first_n" | "always_fail" | "delay"
	FailCount int    `json:"fail_count"` // for fail_first_n
	DelayMs   int    `json:"delay_ms"`   // for delay mode
}

// Fixture manages test topic + subscription lifecycle and fake-receiver config.
type Fixture struct {
	adminURL    string
	receiverURL string
	client      *http.Client

	topicID         string
	subscriptionIDs []string
}

// NewFixture creates a new Fixture with the given admin and receiver URLs.
func NewFixture(adminURL, receiverURL string) *Fixture {
	return &Fixture{
		adminURL:    adminURL,
		receiverURL: receiverURL,
		client:      &http.Client{},
	}
}

// Create sets up a topic with the given number of subscriptions, configures the
// fake-receiver, and resets its event store. The targetGRPCAddr should be the
// gRPC address of the fake-receiver (e.g. "grpc://localhost:50051").
func (f *Fixture) Create(topic string, subscriptions int, targetGRPCAddr string, rcvCfg ReceiverConfig) error {
	// 1. Create topic
	topicID, err := f.createTopic(topic)
	if err != nil {
		return fmt.Errorf("create topic: %w", err)
	}
	f.topicID = topicID

	// 2. Create subscriptions
	for i := 0; i < subscriptions; i++ {
		subName := fmt.Sprintf("sub-%d", i)
		subID, err := f.createSubscription(topicID, subName, targetGRPCAddr)
		if err != nil {
			return fmt.Errorf("create subscription %s: %w", subName, err)
		}
		f.subscriptionIDs = append(f.subscriptionIDs, subID)
	}

	// 3. Configure fake-receiver
	if err := f.configureReceiver(rcvCfg); err != nil {
		return fmt.Errorf("configure receiver: %w", err)
	}

	// 4. Reset event store
	if err := f.resetEvents(); err != nil {
		return fmt.Errorf("reset events: %w", err)
	}

	return nil
}

// Teardown deletes all subscriptions then the topic.
func (f *Fixture) Teardown() error {
	// Delete subscriptions first (topic cannot be deleted while it has subscriptions)
	for _, subID := range f.subscriptionIDs {
		if err := f.deleteSubscription(subID); err != nil {
			return fmt.Errorf("delete subscription %s: %w", subID, err)
		}
	}
	f.subscriptionIDs = nil

	// Delete topic
	if f.topicID != "" {
		if err := f.deleteTopic(f.topicID); err != nil {
			return fmt.Errorf("delete topic %s: %w", f.topicID, err)
		}
		f.topicID = ""
	}

	return nil
}

// ReceiverEventCount returns the number of events received by the fake-receiver.
func (f *Fixture) ReceiverEventCount() (int, error) {
	resp, err := f.client.Get(f.receiverURL + "/events/count")
	if err != nil {
		return 0, fmt.Errorf("GET /events/count: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("GET /events/count: status %d: %s", resp.StatusCode, body)
	}

	var result struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, fmt.Errorf("decode event count: %w", err)
	}
	return result.Count, nil
}

// TopicID returns the created topic ID, or empty string if not created.
func (f *Fixture) TopicID() string {
	return f.topicID
}

// SubscriptionIDs returns the created subscription IDs.
func (f *Fixture) SubscriptionIDs() []string {
	return f.subscriptionIDs
}

func (f *Fixture) createTopic(name string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"name":       name,
		"partitions": 6,
	})
	if err != nil {
		return "", err
	}

	resp, err := f.client.Post(f.adminURL+"/v1/admin/topics", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("POST /v1/admin/topics: status %d: %s", resp.StatusCode, respBody)
	}

	var result struct {
		Topic struct {
			ID string `json:"id"`
		} `json:"topic"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode topic response: %w", err)
	}
	return result.Topic.ID, nil
}

func (f *Fixture) createSubscription(topicID, name, targetGRPCAddr string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"name":            name,
		"topic_id":        topicID,
		"target_endpoint": targetGRPCAddr,
		"target_method":   "target.v1.TargetService/Deliver",
	})
	if err != nil {
		return "", err
	}

	resp, err := f.client.Post(f.adminURL+"/v1/admin/subscriptions", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("POST /v1/admin/subscriptions: status %d: %s", resp.StatusCode, respBody)
	}

	var result struct {
		Subscription struct {
			ID string `json:"id"`
		} `json:"subscription"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode subscription response: %w", err)
	}
	return result.Subscription.ID, nil
}

func (f *Fixture) deleteSubscription(id string) error {
	req, err := http.NewRequest(http.MethodDelete, f.adminURL+"/v1/admin/subscriptions/"+id, nil)
	if err != nil {
		return err
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("DELETE /v1/admin/subscriptions/%s: status %d: %s", id, resp.StatusCode, body)
	}
	return nil
}

func (f *Fixture) deleteTopic(id string) error {
	req, err := http.NewRequest(http.MethodDelete, f.adminURL+"/v1/admin/topics/"+id, nil)
	if err != nil {
		return err
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("DELETE /v1/admin/topics/%s: status %d: %s", id, resp.StatusCode, body)
	}
	return nil
}

func (f *Fixture) configureReceiver(cfg ReceiverConfig) error {
	body, err := json.Marshal(cfg)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPut, f.receiverURL+"/config", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("PUT /config: status %d: %s", resp.StatusCode, respBody)
	}
	return nil
}

func (f *Fixture) resetEvents() error {
	req, err := http.NewRequest(http.MethodDelete, f.receiverURL+"/events", nil)
	if err != nil {
		return err
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("DELETE /events: status %d: %s", resp.StatusCode, body)
	}
	return nil
}
