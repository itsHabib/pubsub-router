package delivery

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"pubsub-router/internal/core"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

// runningConsumer tracks a running consumer goroutine.
type runningConsumer struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// Dispatcher manages the lifecycle of Kafka consumer goroutines.
// It starts, stops, and restarts consumers as subscriptions change.
type Dispatcher struct {
	brokers []string
	pool    *GRPCPool
	dlq     *DLQWriter
	metrics *Metrics
	cache   *SubscriptionCache
	admin   *kadm.Client
	adminKgo *kgo.Client

	mu        sync.Mutex
	consumers map[string]*runningConsumer // keyed by subscription ID
}

// NewDispatcher creates a Dispatcher with access to the shared resources.
func NewDispatcher(brokers []string, pool *GRPCPool, dlq *DLQWriter, m *Metrics, cache *SubscriptionCache) (*Dispatcher, error) {
	adminKgo, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return nil, fmt.Errorf("creating dispatcher admin kafka client: %w", err)
	}
	return &Dispatcher{
		brokers:   brokers,
		pool:      pool,
		dlq:       dlq,
		metrics:   m,
		cache:     cache,
		admin:     kadm.NewClient(adminKgo),
		adminKgo:  adminKgo,
		consumers: make(map[string]*runningConsumer),
	}, nil
}

// Start initializes the dispatcher by seeding from the current cache state,
// then registers a callback to receive future subscription changes.
func (d *Dispatcher) Start(ctx context.Context) {
	// Seed with currently known subscriptions.
	existing := d.cache.All()
	if len(existing) > 0 {
		d.handleChanges(ctx, existing, nil, nil)
	}

	// Register for future changes.
	d.cache.Subscribe(func(added, removed, updated []core.Subscription) {
		d.handleChanges(ctx, added, removed, updated)
	})
}

// Stop cancels all running consumers and waits for them to finish.
func (d *Dispatcher) Stop() {
	d.mu.Lock()
	toStop := make(map[string]*runningConsumer, len(d.consumers))
	for id, rc := range d.consumers {
		toStop[id] = rc
	}
	d.mu.Unlock()

	for _, rc := range toStop {
		rc.cancel()
	}
	for _, rc := range toStop {
		<-rc.done
	}
	d.adminKgo.Close()
}

// handleChanges processes subscription lifecycle events.
func (d *Dispatcher) handleChanges(ctx context.Context, added, removed, updated []core.Subscription) {
	for _, sub := range removed {
		// Delete the consumer group so a future re-add starts from the latest offset.
		d.stopConsumerAndDeleteGroup(ctx, sub.ID)
	}

	for _, sub := range updated {
		if sub.Enabled {
			// Config-only change (still enabled): stop and restart, preserving offsets.
			d.stopConsumer(sub.ID)
			d.startConsumer(ctx, sub)
		} else {
			// Subscription disabled: delete consumer group so re-enable starts from latest.
			d.stopConsumerAndDeleteGroup(ctx, sub.ID)
		}
	}

	for _, sub := range added {
		if sub.Enabled {
			d.startConsumer(ctx, sub)
		}
	}
}

// startConsumer launches a new consumer goroutine for the subscription.
func (d *Dispatcher) startConsumer(ctx context.Context, sub core.Subscription) {
	topicName, ok := d.cache.TopicName(sub.TopicID)
	if !ok {
		slog.Warn("delivery: topic name not found, cannot start consumer",
			slog.String("subscription_id", sub.ID),
			slog.String("topic_id", sub.TopicID))
		return
	}

	consumerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	rc := &runningConsumer{cancel: cancel, done: done}

	d.mu.Lock()
	d.consumers[sub.ID] = rc
	d.mu.Unlock()

	c := newConsumer(sub, topicName, d.brokers, d.pool, d.dlq, d.metrics)

	go func() {
		defer close(done)
		defer func() {
			d.mu.Lock()
			delete(d.consumers, sub.ID)
			d.mu.Unlock()
		}()
		slog.Info("delivery: starting consumer",
			slog.String("subscription_id", sub.ID),
			slog.String("topic", topicName))
		c.Run(consumerCtx)
		slog.Info("delivery: consumer stopped",
			slog.String("subscription_id", sub.ID))
	}()
}

// stopConsumer cancels a running consumer and waits for it to exit.
func (d *Dispatcher) stopConsumer(subID string) {
	d.mu.Lock()
	rc, ok := d.consumers[subID]
	if ok {
		delete(d.consumers, subID)
	}
	d.mu.Unlock()

	if ok {
		slog.Info("delivery: stopping consumer", slog.String("subscription_id", subID))
		rc.cancel()
		<-rc.done
	}
}

// stopConsumerAndDeleteGroup stops the consumer then deletes its Kafka consumer
// group so that when the subscription is re-added, the new consumer starts from
// the latest offset rather than resuming from previously committed offsets.
func (d *Dispatcher) stopConsumerAndDeleteGroup(ctx context.Context, subID string) {
	d.stopConsumer(subID)

	groupID := "sub-" + subID
	resp, err := d.admin.DeleteGroups(ctx, groupID)
	if err != nil {
		slog.Warn("delivery: failed to delete consumer group",
			slog.String("subscription_id", subID),
			slog.String("group", groupID),
			slog.String("error", err.Error()))
		return
	}
	for _, g := range resp.Sorted() {
		if g.Err != nil {
			slog.Warn("delivery: consumer group delete error",
				slog.String("group", g.Group),
				slog.String("error", g.Err.Error()))
		} else {
			slog.Info("delivery: consumer group deleted",
				slog.String("subscription_id", subID),
				slog.String("group", groupID))
		}
	}
}
