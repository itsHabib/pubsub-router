//go:build e2e

package e2e

import (
	"math/rand"
	"testing"
	"time"

	fakereceiver "pubsub-router/tests/fake-receiver"
	"pubsub-router/tests/helpers"
)

// TestGoldenPath verifies that a single published event is delivered
// to the fake gRPC receiver through the full pipeline:
// Admin (topic+sub) -> Ingest (publish) -> Kafka -> Delivery -> gRPC target.
func TestGoldenPath(t *testing.T) {
	ctx := helpers.SetupScenario(t, "golden", nil)
	helpers.WaitForConfigPropagation()

	// Publish one event.
	event := helpers.Event{
		Type:    "test.golden",
		Source:  "e2e",
		Subject: "gold-1",
		Payload: []byte("hello"),
	}
	result, err := ctx.Ingest.Publish(ctx.TopicName, event)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if result.ID == "" {
		t.Fatal("publish returned empty event ID")
	}

	// Wait for the event to arrive at the fake receiver.
	events, err := ctx.Receiver.WaitForEvents(ctx.SubscriptionID, 1, 15*time.Second)
	if err != nil {
		t.Fatalf("wait for events: %v", err)
	}

	// Assert on the delivered event.
	got := events[0]
	if got.Type != "test.golden" {
		t.Errorf("event type: got %q, want %q", got.Type, "test.golden")
	}
	if got.Source != "e2e" {
		t.Errorf("event source: got %q, want %q", got.Source, "e2e")
	}
	if got.Subject != "gold-1" {
		t.Errorf("event subject: got %q, want %q", got.Subject, "gold-1")
	}
	if got.Attempt != 1 {
		t.Errorf("attempt: got %d, want 1", got.Attempt)
	}

	// Metrics: ingest_events_total should have incremented.
	ingestMetricsURL := ctx.Addrs.IngestURL + "/metrics"
	val, err := helpers.ScrapeMetric(ingestMetricsURL, "ingest_events_total", map[string]string{
		"topic":  ctx.TopicName,
		"status": "success",
	})
	if err != nil {
		t.Errorf("scrape ingest_events_total: %v", err)
	} else if val < 1 {
		t.Errorf("ingest_events_total: got %.0f, want >= 1", val)
	}
}

// TestRetryThenSuccess verifies that transient failures trigger retries
// and delivery eventually succeeds when the target recovers.
func TestRetryThenSuccess(t *testing.T) {
	ctx := helpers.SetupScenario(t, "retry", func(opts *helpers.SubOpts) {
		attempts := 5
		opts.RetryMaxAttempts = attempts
		backoff := 200
		opts.RetryInitialBackoffMs = backoff
		maxBackoff := 1000
		opts.RetryMaxBackoffMs = maxBackoff
	})

	// Configure fake receiver: fail first 2 attempts, succeed on 3rd.
	err := ctx.Receiver.SetConfig(fakereceiver.FailureConfig{
		Mode:      fakereceiver.ModeFailFirstN,
		FailCount: 2,
		FailCode:  "UNAVAILABLE",
	})
	if err != nil {
		t.Fatalf("set receiver config: %v", err)
	}

	helpers.WaitForConfigPropagation()

	// Publish one event.
	_, err = ctx.Ingest.Publish(ctx.TopicName, helpers.Event{
		Type:    "test.retry",
		Source:  "e2e",
		Subject: "retry-1",
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	// Wait for 3 delivery attempts (2 failed + 1 success).
	events, err := ctx.Receiver.WaitForEvents(ctx.SubscriptionID, 3, 30*time.Second)
	if err != nil {
		t.Fatalf("wait for events: %v", err)
	}

	if len(events) != 3 {
		t.Fatalf("expected 3 delivery attempts, got %d", len(events))
	}

	// Verify attempt numbers increment correctly.
	for i, evt := range events {
		expected := int32(i + 1)
		if evt.Attempt != expected {
			t.Errorf("event[%d] attempt: got %d, want %d", i, evt.Attempt, expected)
		}
	}

	// Metrics: delivery_success_total should have incremented.
	deliveryMetricsURL := ctx.Addrs.DeliveryURL + "/metrics"
	val, err := helpers.ScrapeMetric(deliveryMetricsURL, "delivery_success_total", map[string]string{
		"subscription_id": ctx.SubscriptionID,
	})
	if err != nil {
		t.Errorf("scrape delivery_success_total: %v", err)
	} else if val < 1 {
		t.Errorf("delivery_success_total: got %.0f, want >= 1", val)
	}
}

// TestDLQAfterMaxAttempts verifies that after exhausting all retry attempts
// the event is routed to the DLQ and no further delivery is attempted.
func TestDLQAfterMaxAttempts(t *testing.T) {
	maxAttempts := 3
	ctx := helpers.SetupScenario(t, "dlq", func(opts *helpers.SubOpts) {
		opts.RetryMaxAttempts = maxAttempts
		backoff := 200
		opts.RetryInitialBackoffMs = backoff
		maxBackoff := 1000
		opts.RetryMaxBackoffMs = maxBackoff
		dlq := true
		opts.DlqEnabled = &dlq
	})

	// Configure fake receiver to always fail.
	err := ctx.Receiver.SetConfig(fakereceiver.FailureConfig{
		Mode:     fakereceiver.ModeAlwaysFail,
		FailCode: "UNAVAILABLE",
	})
	if err != nil {
		t.Fatalf("set receiver config: %v", err)
	}

	helpers.WaitForConfigPropagation()

	// Publish one event.
	_, err = ctx.Ingest.Publish(ctx.TopicName, helpers.Event{
		Type:    "test.dlq",
		Source:  "e2e",
		Subject: "dlq-1",
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	// Wait for exactly maxAttempts delivery attempts.
	events, err := ctx.Receiver.WaitForEvents(ctx.SubscriptionID, maxAttempts, 30*time.Second)
	if err != nil {
		t.Fatalf("wait for events: %v", err)
	}

	// Allow a short grace period, then confirm no additional attempts arrived.
	time.Sleep(3 * time.Second)
	finalEvents, err := ctx.Receiver.GetEvents(ctx.SubscriptionID)
	if err != nil {
		t.Fatalf("get final events: %v", err)
	}
	if len(finalEvents) != maxAttempts {
		t.Errorf("expected exactly %d delivery attempts, got %d", maxAttempts, len(finalEvents))
	}

	// Verify all attempts are present.
	for i, evt := range events {
		expected := int32(i + 1)
		if evt.Attempt != expected {
			t.Errorf("event[%d] attempt: got %d, want %d", i, evt.Attempt, expected)
		}
	}

	// Metrics: delivery_dlq_total should have incremented.
	deliveryMetricsURL := ctx.Addrs.DeliveryURL + "/metrics"
	val, err := helpers.ScrapeMetric(deliveryMetricsURL, "delivery_dlq_total", map[string]string{
		"subscription_id": ctx.SubscriptionID,
	})
	if err != nil {
		t.Errorf("scrape delivery_dlq_total: %v", err)
	} else if val < 1 {
		t.Errorf("delivery_dlq_total: got %.0f, want >= 1", val)
	}
}

// TestDisableEnableSubscription verifies that a disabled subscription
// receives zero deliveries, and re-enabling resumes delivery.
func TestDisableEnableSubscription(t *testing.T) {
	ctx := helpers.SetupScenario(t, "disable", nil)
	helpers.WaitForConfigPropagation()

	// Step 1: Publish event A, confirm delivery works.
	_, err := ctx.Ingest.Publish(ctx.TopicName, helpers.Event{
		Type:    "test.disable",
		Source:  "e2e",
		Subject: "event-a",
	})
	if err != nil {
		t.Fatalf("publish event A: %v", err)
	}

	events, err := ctx.Receiver.WaitForEvents(ctx.SubscriptionID, 1, 15*time.Second)
	if err != nil {
		t.Fatalf("wait for event A: %v", err)
	}
	if events[0].Subject != "event-a" {
		t.Errorf("event A subject: got %q, want %q", events[0].Subject, "event-a")
	}

	// Step 2: Disable the subscription.
	_, err = ctx.Admin.PatchSubscription(ctx.SubscriptionID, map[string]any{"enabled": false})
	if err != nil {
		t.Fatalf("disable subscription: %v", err)
	}
	helpers.WaitForConfigPropagation()

	// Step 3: Publish event B while disabled.
	if err := ctx.Receiver.ClearEvents(); err != nil {
		t.Fatalf("clear events: %v", err)
	}

	_, err = ctx.Ingest.Publish(ctx.TopicName, helpers.Event{
		Type:    "test.disable",
		Source:  "e2e",
		Subject: "event-b",
	})
	if err != nil {
		t.Fatalf("publish event B: %v", err)
	}

	// Wait 10s -- no events should arrive.
	time.Sleep(10 * time.Second)
	eventsAfterDisable, err := ctx.Receiver.GetEvents(ctx.SubscriptionID)
	if err != nil {
		t.Fatalf("get events after disable: %v", err)
	}
	if len(eventsAfterDisable) != 0 {
		t.Errorf("expected 0 events while disabled, got %d", len(eventsAfterDisable))
	}

	// Step 4: Re-enable the subscription.
	_, err = ctx.Admin.PatchSubscription(ctx.SubscriptionID, map[string]any{"enabled": true})
	if err != nil {
		t.Fatalf("re-enable subscription: %v", err)
	}
	helpers.WaitForConfigPropagation()

	// Step 5: Publish event C and confirm delivery resumes.
	_, err = ctx.Ingest.Publish(ctx.TopicName, helpers.Event{
		Type:    "test.disable",
		Source:  "e2e",
		Subject: "event-c",
	})
	if err != nil {
		t.Fatalf("publish event C: %v", err)
	}

	eventsAfterEnable, err := ctx.Receiver.WaitForEvents(ctx.SubscriptionID, 1, 15*time.Second)
	if err != nil {
		t.Fatalf("wait for event C: %v", err)
	}

	// At least event C should be delivered. Event B may or may not appear
	// depending on offset semantics, but the key invariant is:
	// zero deliveries occurred while the subscription was disabled.
	hasEventC := false
	for _, evt := range eventsAfterEnable {
		if evt.Subject == "event-c" {
			hasEventC = true
			break
		}
	}
	if !hasEventC {
		t.Error("event C was not delivered after re-enabling subscription")
	}

	// Metrics: delivery_success_total should have incremented (for events A and C at minimum).
	deliveryMetricsURL := ctx.Addrs.DeliveryURL + "/metrics"
	val, err := helpers.ScrapeMetric(deliveryMetricsURL, "delivery_success_total", map[string]string{
		"subscription_id": ctx.SubscriptionID,
	})
	if err != nil {
		t.Errorf("scrape delivery_success_total: %v", err)
	} else if val < 1 {
		t.Errorf("delivery_success_total: got %.0f, want >= 1", val)
	}
}

// TestAttributeFilter verifies that subscription attribute filters (AND logic)
// deliver only matching events and silently skip non-matching ones.
func TestAttributeFilter(t *testing.T) {
	ctx := helpers.SetupScenario(t, "filter", func(opts *helpers.SubOpts) {
		opts.Filter = map[string]string{"env": "prod"}
	})
	helpers.WaitForConfigPropagation()

	// Publish a matching event.
	_, err := ctx.Ingest.Publish(ctx.TopicName, helpers.Event{
		Type:       "test.filter",
		Source:     "e2e",
		Subject:    "match-1",
		Attributes: map[string]string{"env": "prod"},
	})
	if err != nil {
		t.Fatalf("publish matching event: %v", err)
	}

	// Publish a non-matching event.
	_, err = ctx.Ingest.Publish(ctx.TopicName, helpers.Event{
		Type:       "test.filter",
		Source:     "e2e",
		Subject:    "nomatch-1",
		Attributes: map[string]string{"env": "staging"},
	})
	if err != nil {
		t.Fatalf("publish non-matching event: %v", err)
	}

	// Wait for the matching event to be delivered.
	events, err := ctx.Receiver.WaitForEvents(ctx.SubscriptionID, 1, 15*time.Second)
	if err != nil {
		t.Fatalf("wait for events: %v", err)
	}

	// Give a short grace period for the non-matching event to be processed (filtered).
	time.Sleep(3 * time.Second)
	allEvents, err := ctx.Receiver.GetEvents(ctx.SubscriptionID)
	if err != nil {
		t.Fatalf("get all events: %v", err)
	}

	// Only the matching event should have been delivered.
	if len(allEvents) != 1 {
		t.Errorf("expected 1 delivered event, got %d", len(allEvents))
	}
	if events[0].Subject != "match-1" {
		t.Errorf("delivered event subject: got %q, want %q", events[0].Subject, "match-1")
	}

	// Metrics: delivery_filtered_total should have incremented for the skipped event.
	deliveryMetricsURL := ctx.Addrs.DeliveryURL + "/metrics"
	val, err := helpers.ScrapeMetric(deliveryMetricsURL, "delivery_filtered_total", map[string]string{
		"subscription_id": ctx.SubscriptionID,
	})
	if err != nil {
		t.Errorf("scrape delivery_filtered_total: %v", err)
	} else if val < 1 {
		t.Errorf("delivery_filtered_total: got %.0f, want >= 1", val)
	}
}

// TestInvalidEventRejected verifies that the ingest API rejects malformed
// events with appropriate HTTP status codes.
func TestInvalidEventRejected(t *testing.T) {
	addrs := helpers.LoadAddrs()
	ingest := helpers.NewIngestClient(addrs.IngestURL)
	admin := helpers.NewAdminClient(addrs.AdminURL)

	// Create a topic so we can test validation (not 404).
	topic, err := admin.CreateTopic("e2e-invalid-" + randomSuffix())
	if err != nil {
		t.Fatalf("create topic: %v", err)
	}
	t.Cleanup(func() { admin.DeleteTopic(topic.ID) })

	// Missing "type" field should return 400.
	status, err := ingest.PublishRaw(topic.Name, helpers.Event{
		Source:  "e2e",
		Subject: "bad-1",
	})
	if err != nil {
		t.Fatalf("publish missing type: %v", err)
	}
	if status != 400 {
		t.Errorf("missing type: got status %d, want 400", status)
	}

	// Publish to a non-existent topic should return 404.
	status, err = ingest.PublishRaw("e2e-nonexistent-topic", helpers.Event{
		Type:   "test.invalid",
		Source: "e2e",
	})
	if err != nil {
		t.Fatalf("publish to nonexistent topic: %v", err)
	}
	if status != 404 {
		t.Errorf("nonexistent topic: got status %d, want 404", status)
	}

	// Metrics: ingest_errors_total should have incremented.
	ingestMetricsURL := addrs.IngestURL + "/metrics"
	val, err := helpers.ScrapeMetric(ingestMetricsURL, "ingest_errors_total", map[string]string{
		"topic":      topic.Name,
		"error_type": "validation",
	})
	if err != nil {
		t.Errorf("scrape ingest_errors_total: %v", err)
	} else if val < 1 {
		t.Errorf("ingest_errors_total: got %.0f, want >= 1", val)
	}
}

func randomSuffix() string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 6)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}
