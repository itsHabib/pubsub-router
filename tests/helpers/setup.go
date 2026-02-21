package helpers

import (
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"

	fakereceiver "pubsub-router/tests/fake-receiver"
)

const (
	defaultAdminURL    = "http://localhost:8080"
	defaultIngestURL   = "http://localhost:8081"
	defaultDeliveryURL = "http://localhost:8082"
	defaultReceiverURL = "http://localhost:50052"

	defaultReceiverGRPCTarget = "grpc://fake-receiver:50051"
	defaultTargetMethod       = "target.v1.EventReceiver/ReceiveEvent"
)

// ServiceAddrs holds the base URLs for all services.
type ServiceAddrs struct {
	AdminURL    string
	IngestURL   string
	DeliveryURL string
	ReceiverURL string
}

// LoadAddrs reads service addresses from environment variables or uses defaults.
func LoadAddrs() ServiceAddrs {
	return ServiceAddrs{
		AdminURL:    envOrDefault("E2E_ADMIN_URL", defaultAdminURL),
		IngestURL:   envOrDefault("E2E_INGEST_URL", defaultIngestURL),
		DeliveryURL: envOrDefault("E2E_DELIVERY_URL", defaultDeliveryURL),
		ReceiverURL: envOrDefault("E2E_RECEIVER_URL", defaultReceiverURL),
	}
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// ScenarioContext holds the resources created for a single E2E scenario.
type ScenarioContext struct {
	T        *testing.T
	Admin    *AdminClient
	Ingest   *IngestClient
	Receiver *ReceiverClient
	Addrs    ServiceAddrs

	TopicName      string
	TopicID        string
	SubName        string
	SubscriptionID string
}

// SetupScenario creates a unique topic and subscription for a test scenario.
// It clears the fake receiver and sets it to success mode.
// The returned context includes cleanup via t.Cleanup.
func SetupScenario(t *testing.T, scenarioName string, subOpts func(*SubOpts)) *ScenarioContext {
	t.Helper()

	addrs := LoadAddrs()
	admin := NewAdminClient(addrs.AdminURL)
	ingest := NewIngestClient(addrs.IngestURL)
	receiver := NewReceiverClient(addrs.ReceiverURL)

	suffix := randomSuffix()
	topicName := fmt.Sprintf("e2e-%s-%s", scenarioName, suffix)
	subName := fmt.Sprintf("e2e-sub-%s-%s", scenarioName, suffix)

	// Clear fake receiver state
	if err := receiver.ClearEvents(); err != nil {
		t.Fatalf("clear receiver events: %v", err)
	}

	// Set receiver to success mode
	if err := receiver.SetConfig(fakereceiver.DefaultFailureConfig()); err != nil {
		t.Fatalf("set receiver config: %v", err)
	}

	// Create topic
	topic, err := admin.CreateTopic(topicName)
	if err != nil {
		t.Fatalf("create topic %q: %v", topicName, err)
	}

	// Build subscription options
	enabled := true
	opts := SubOpts{
		Name:           subName,
		TopicID:        topic.ID,
		TargetEndpoint: defaultReceiverGRPCTarget,
		TargetMethod:   defaultTargetMethod,
		Enabled:        &enabled,
	}
	if subOpts != nil {
		subOpts(&opts)
	}

	// Create subscription
	sub, err := admin.CreateSubscription(opts)
	if err != nil {
		// Cleanup topic if subscription creation fails
		admin.DeleteTopic(topic.ID)
		t.Fatalf("create subscription %q: %v", subName, err)
	}

	ctx := &ScenarioContext{
		T:              t,
		Admin:          admin,
		Ingest:         ingest,
		Receiver:       receiver,
		Addrs:          addrs,
		TopicName:      topicName,
		TopicID:        topic.ID,
		SubName:        subName,
		SubscriptionID: sub.ID,
	}

	// Register cleanup
	t.Cleanup(func() {
		admin.DeleteSubscription(sub.ID)
		admin.DeleteTopic(topic.ID)
	})

	return ctx
}

// WaitForConfigPropagation waits for the delivery service to pick up
// subscription changes (config poll interval is 5s).
func WaitForConfigPropagation() {
	time.Sleep(6 * time.Second)
}

func randomSuffix() string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 6)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}
