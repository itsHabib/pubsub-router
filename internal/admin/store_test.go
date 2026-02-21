package admin

import (
	"context"
	"testing"
	"time"

	"pubsub-router/internal/core"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestStore_CreateAndGetTopic(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	topic := core.Topic{
		ID:             "t-1",
		Name:           "test-topic",
		Partitions:     6,
		RetentionHours: 168,
		CreatedAt:      time.Now().UTC().Truncate(time.Second),
	}

	if err := store.CreateTopic(ctx, topic); err != nil {
		t.Fatalf("create topic: %v", err)
	}

	got, err := store.GetTopic(ctx, "t-1")
	if err != nil {
		t.Fatalf("get topic: %v", err)
	}
	if got == nil {
		t.Fatal("expected topic, got nil")
	}
	if got.Name != "test-topic" {
		t.Errorf("expected name test-topic, got %s", got.Name)
	}
}

func TestStore_CreateTopicDuplicate(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	topic := core.Topic{ID: "t-1", Name: "dup-topic", Partitions: 6, RetentionHours: 168, CreatedAt: time.Now().UTC()}
	if err := store.CreateTopic(ctx, topic); err != nil {
		t.Fatalf("create topic: %v", err)
	}
	topic.ID = "t-2"
	err := store.CreateTopic(ctx, topic)
	if err == nil {
		t.Fatal("expected error for duplicate topic name")
	}
	if !isUniqueViolation(err) {
		t.Errorf("expected unique violation, got: %v", err)
	}
}

func TestStore_ListTopics(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	topics, err := store.ListTopics(ctx)
	if err != nil {
		t.Fatalf("list topics: %v", err)
	}
	if len(topics) != 0 {
		t.Errorf("expected 0 topics, got %d", len(topics))
	}

	store.CreateTopic(ctx, core.Topic{ID: "t-1", Name: "topic-aaa", Partitions: 3, RetentionHours: 24, CreatedAt: time.Now().UTC()})
	store.CreateTopic(ctx, core.Topic{ID: "t-2", Name: "topic-bbb", Partitions: 6, RetentionHours: 168, CreatedAt: time.Now().UTC()})

	topics, err = store.ListTopics(ctx)
	if err != nil {
		t.Fatalf("list topics: %v", err)
	}
	if len(topics) != 2 {
		t.Errorf("expected 2 topics, got %d", len(topics))
	}
}

func TestStore_DeleteTopic(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	store.CreateTopic(ctx, core.Topic{ID: "t-1", Name: "del-topic", Partitions: 6, RetentionHours: 168, CreatedAt: time.Now().UTC()})
	if err := store.DeleteTopic(ctx, "t-1"); err != nil {
		t.Fatalf("delete topic: %v", err)
	}

	got, _ := store.GetTopic(ctx, "t-1")
	if got != nil {
		t.Error("expected topic to be deleted")
	}
}

func TestStore_DeleteTopicNotFound(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	err := store.DeleteTopic(ctx, "nonexistent")
	if err == nil {
		t.Fatal("expected error for deleting nonexistent topic")
	}
}

func TestStore_TopicHasSubscriptions(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	store.CreateTopic(ctx, core.Topic{ID: "t-1", Name: "has-subs", Partitions: 6, RetentionHours: 168, CreatedAt: time.Now().UTC()})

	has, _ := store.TopicHasSubscriptions(ctx, "t-1")
	if has {
		t.Error("expected no subscriptions")
	}

	now := time.Now().UTC()
	store.CreateSubscription(ctx, core.Subscription{
		ID: "s-1", Name: "sub-one", TopicID: "t-1",
		Filter:                 map[string]string{},
		TargetEndpoint:         "grpc://localhost:50051",
		TargetMethod:           "test/Method",
		RetryMaxAttempts:       5,
		RetryInitialBackoffMs:  500,
		RetryMaxBackoffMs:      30000,
		RetryBackoffMultiplier: 2.0,
		DLQEnabled:             true,
		Enabled:                true,
		CreatedAt:              now,
		UpdatedAt:              now,
	})

	has, _ = store.TopicHasSubscriptions(ctx, "t-1")
	if !has {
		t.Error("expected subscriptions")
	}
}

func TestStore_SubscriptionCRUD(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	store.CreateTopic(ctx, core.Topic{ID: "t-1", Name: "sub-topic", Partitions: 6, RetentionHours: 168, CreatedAt: time.Now().UTC()})

	now := time.Now().UTC()
	sub := core.Subscription{
		ID: "s-1", Name: "my-sub", TopicID: "t-1",
		Filter:                 map[string]string{"env": "prod"},
		TargetEndpoint:         "grpc://svc:50051",
		TargetMethod:           "pkg.Svc/Method",
		RetryMaxAttempts:       3,
		RetryInitialBackoffMs:  200,
		RetryMaxBackoffMs:      10000,
		RetryBackoffMultiplier: 1.5,
		DLQEnabled:             true,
		Enabled:                true,
		CreatedAt:              now,
		UpdatedAt:              now,
	}

	if err := store.CreateSubscription(ctx, sub); err != nil {
		t.Fatalf("create subscription: %v", err)
	}

	got, err := store.GetSubscription(ctx, "s-1")
	if err != nil {
		t.Fatalf("get subscription: %v", err)
	}
	if got == nil {
		t.Fatal("expected subscription, got nil")
	}
	if got.Name != "my-sub" {
		t.Errorf("expected name my-sub, got %s", got.Name)
	}
	if got.Filter["env"] != "prod" {
		t.Errorf("expected filter env=prod, got %v", got.Filter)
	}

	// Update
	updated, err := store.UpdateSubscription(ctx, "s-1", map[string]any{"enabled": false})
	if err != nil {
		t.Fatalf("update subscription: %v", err)
	}
	if updated.Enabled {
		t.Error("expected enabled=false")
	}

	// List
	subs, err := store.ListSubscriptions(ctx, "")
	if err != nil {
		t.Fatalf("list subscriptions: %v", err)
	}
	if len(subs) != 1 {
		t.Errorf("expected 1 subscription, got %d", len(subs))
	}

	// List by topic
	subs, err = store.ListSubscriptions(ctx, "t-1")
	if err != nil {
		t.Fatalf("list subscriptions by topic: %v", err)
	}
	if len(subs) != 1 {
		t.Errorf("expected 1 subscription, got %d", len(subs))
	}

	// Delete
	if err := store.DeleteSubscription(ctx, "s-1"); err != nil {
		t.Fatalf("delete subscription: %v", err)
	}
	got, _ = store.GetSubscription(ctx, "s-1")
	if got != nil {
		t.Error("expected subscription to be deleted")
	}
}

func TestStore_ConfigVersion(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	v, _, err := store.GetConfigVersion(ctx)
	if err != nil {
		t.Fatalf("get config version: %v", err)
	}
	if v != 0 {
		t.Errorf("expected initial version 0, got %d", v)
	}

	if err := store.IncrConfigVersion(ctx); err != nil {
		t.Fatalf("incr config version: %v", err)
	}

	v, _, err = store.GetConfigVersion(ctx)
	if err != nil {
		t.Fatalf("get config version: %v", err)
	}
	if v != 1 {
		t.Errorf("expected version 1, got %d", v)
	}

	store.IncrConfigVersion(ctx)
	store.IncrConfigVersion(ctx)
	v, _, _ = store.GetConfigVersion(ctx)
	if v != 3 {
		t.Errorf("expected version 3, got %d", v)
	}
}
