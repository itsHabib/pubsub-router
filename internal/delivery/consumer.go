package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"pubsub-router/internal/core"
	targetv1 "pubsub-router/proto/target/v1"

	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	kafkaConsumerTopicPrefix = "pubsub."
	grpcCallTimeout          = 5 * time.Second
)

// topicResolver looks up a topic name by ID.
type topicResolver interface {
	TopicName(topicID string) (string, bool)
}

// Consumer manages a single Kafka consumer loop for one subscription.
type Consumer struct {
	sub      core.Subscription
	topicName string
	brokers  []string
	pool     *GRPCPool
	dlq      *DLQWriter
	metrics  *Metrics
}

// newConsumer creates a Consumer for the given subscription.
func newConsumer(sub core.Subscription, topicName string, brokers []string, pool *GRPCPool, dlq *DLQWriter, m *Metrics) *Consumer {
	return &Consumer{
		sub:       sub,
		topicName: topicName,
		brokers:   brokers,
		pool:      pool,
		dlq:       dlq,
		metrics:   m,
	}
}

// Run starts the Kafka consumer loop. It blocks until ctx is cancelled.
func (c *Consumer) Run(ctx context.Context) {
	kafkaTopic := kafkaConsumerTopicPrefix + c.topicName
	groupID := "sub-" + c.sub.ID

	client, err := kgo.NewClient(
		kgo.SeedBrokers(c.brokers...),
		kgo.ConsumerGroup(groupID),
		kgo.ConsumeTopics(kafkaTopic),
		// For new consumer groups (no committed offsets), start from the end.
		// Groups with committed offsets always resume from those offsets.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()),
	)
	if err != nil {
		slog.Error("delivery: failed to create kafka consumer",
			slog.String("subscription_id", c.sub.ID),
			slog.String("error", err.Error()))
		return
	}
	defer client.Close()

	slog.Info("delivery: consumer started",
		slog.String("subscription_id", c.sub.ID),
		slog.String("topic", kafkaTopic),
		slog.String("group", groupID))

	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return
		}
		if fetches.IsClientClosed() {
			return
		}

		fetches.EachError(func(t string, p int32, err error) {
			slog.Warn("delivery: fetch error",
				slog.String("topic", t),
				slog.Int("partition", int(p)),
				slog.String("error", err.Error()))
		})

		// Update consumer lag metric: sum (HighWatermark - lastOffset - 1) per partition.
		var totalLag int64
		fetches.EachPartition(func(p kgo.FetchTopicPartition) {
			if p.Err != nil {
				return
			}
			if len(p.Records) > 0 {
				lastOffset := p.Records[len(p.Records)-1].Offset
				lag := p.HighWatermark - lastOffset - 1
				if lag < 0 {
					lag = 0
				}
				totalLag += lag
			}
		})
		c.metrics.ConsumerLag.WithLabelValues(c.sub.ID).Set(float64(totalLag))

		var toCommit []*kgo.Record
		fetches.EachRecord(func(record *kgo.Record) {
			c.processRecord(ctx, record)
			toCommit = append(toCommit, record)
		})

		c.metrics.BatchSize.WithLabelValues(c.sub.ID).Observe(float64(len(toCommit)))

		if len(toCommit) > 0 {
			if err := client.CommitRecords(ctx, toCommit...); err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Warn("delivery: failed to commit offsets",
					slog.String("subscription_id", c.sub.ID),
					slog.String("error", err.Error()))
			}
		}
	}
}

// processRecord handles a single Kafka record: deserialize → filter → deliver.
func (c *Consumer) processRecord(ctx context.Context, record *kgo.Record) {
	var envelope core.EventEnvelope
	if err := json.Unmarshal(record.Value, &envelope); err != nil {
		slog.Warn("delivery: failed to unmarshal event, skipping",
			slog.String("subscription_id", c.sub.ID),
			slog.String("error", err.Error()))
		return
	}

	// Apply attribute filter (AND logic).
	if !matchesFilter(envelope.Attributes, c.sub.Filter) {
		c.metrics.FilteredTotal.WithLabelValues(c.sub.ID).Inc()
		return
	}

	startTime := time.Now()
	outcome := c.deliver(ctx, &envelope, record.Value)
	elapsed := time.Since(startTime).Seconds()
	c.metrics.Latency.WithLabelValues(c.sub.ID, outcome).Observe(elapsed)
}

// deliver attempts to deliver an event with retries. Returns the outcome label.
func (c *Consumer) deliver(ctx context.Context, envelope *core.EventEnvelope, rawValue []byte) string {
	retryCfg := RetryConfig{
		MaxAttempts:       c.sub.RetryMaxAttempts,
		InitialBackoffMs:  c.sub.RetryInitialBackoffMs,
		MaxBackoffMs:      c.sub.RetryMaxBackoffMs,
		BackoffMultiplier: c.sub.RetryBackoffMultiplier,
	}
	if retryCfg.MaxAttempts <= 0 {
		retryCfg.MaxAttempts = 5
	}
	if retryCfg.InitialBackoffMs <= 0 {
		retryCfg.InitialBackoffMs = 500
	}
	if retryCfg.MaxBackoffMs <= 0 {
		retryCfg.MaxBackoffMs = 30000
	}
	if retryCfg.BackoffMultiplier <= 0 {
		retryCfg.BackoffMultiplier = 2.0
	}

	grpcClient, err := c.pool.Get(c.sub.TargetEndpoint)
	if err != nil {
		slog.Error("delivery: cannot get gRPC client",
			slog.String("subscription_id", c.sub.ID),
			slog.String("endpoint", c.sub.TargetEndpoint),
			slog.String("error", err.Error()))
		c.routeToDLQ(ctx, rawValue, 0, fmt.Sprintf("cannot dial gRPC endpoint: %v", err))
		return "dlq"
	}

	var lastErr error
	var lastResp *targetv1.EventResponse

	for attempt := 1; attempt <= retryCfg.MaxAttempts; attempt++ {
		if ctx.Err() != nil {
			return "cancelled"
		}

		// Wait before retry (not before first attempt).
		if attempt > 1 {
			wait := Backoff(attempt, retryCfg)
			c.metrics.RetryBackoff.WithLabelValues(c.sub.ID).Observe(wait.Seconds())
			select {
			case <-ctx.Done():
				return "cancelled"
			case <-time.After(wait):
			}
			c.metrics.RetriesTotal.WithLabelValues(c.sub.ID).Inc()
		}

		req := &targetv1.EventRequest{
			Id:             envelope.ID,
			Type:           envelope.Type,
			Source:         envelope.Source,
			Subject:        envelope.Subject,
			Time:           envelope.Time.Format(time.RFC3339),
			Attributes:     envelope.Attributes,
			Payload:        envelope.Payload,
			ContentType:    envelope.ContentType,
			SubscriptionId: c.sub.ID,
			Attempt:        int32(attempt),
		}

		callCtx, cancel := context.WithTimeout(ctx, grpcCallTimeout)
		grpcStart := time.Now()
		resp, err := grpcClient.ReceiveEvent(callCtx, req)
		grpcElapsed := time.Since(grpcStart).Seconds()
		cancel()

		if err == nil && resp != nil && resp.Ack {
			// Success.
			c.metrics.GRPCCallSeconds.WithLabelValues(c.sub.ID, "ok").Observe(grpcElapsed)
			c.metrics.SuccessTotal.WithLabelValues(c.sub.ID).Inc()
			return "success"
		}

		lastErr = err
		lastResp = resp

		// Determine gRPC call status for the metric.
		if err != nil {
			c.metrics.GRPCCallSeconds.WithLabelValues(c.sub.ID, "error").Observe(grpcElapsed)
		} else {
			c.metrics.GRPCCallSeconds.WithLabelValues(c.sub.ID, "nack").Observe(grpcElapsed)
		}

		// Check if we should retry.
		if !IsRetryable(err, resp) {
			// Terminal error — do not retry.
			slog.Warn("delivery: terminal error, dropping event",
				slog.String("subscription_id", c.sub.ID),
				slog.String("event_id", envelope.ID),
				slog.Int("attempt", attempt))
			return "terminal"
		}

		slog.Info("delivery: attempt failed, will retry",
			slog.String("subscription_id", c.sub.ID),
			slog.String("event_id", envelope.ID),
			slog.Int("attempt", attempt),
			slog.Int("max_attempts", retryCfg.MaxAttempts))
	}

	// Exhausted all attempts.
	reason := "max attempts exceeded"
	if lastErr != nil {
		reason = fmt.Sprintf("max attempts exceeded: %v", lastErr)
	} else if lastResp != nil {
		reason = fmt.Sprintf("max attempts exceeded: nack: %s", lastResp.Message)
	}

	if c.sub.DLQEnabled {
		c.routeToDLQ(ctx, rawValue, retryCfg.MaxAttempts, reason)
		return "dlq"
	}

	slog.Warn("delivery: dropped event after max attempts (DLQ disabled)",
		slog.String("subscription_id", c.sub.ID),
		slog.String("event_id", envelope.ID))
	return "dropped"
}

// routeToDLQ writes the event to the dead-letter queue.
func (c *Consumer) routeToDLQ(ctx context.Context, rawValue []byte, attempts int, reason string) {
	if err := c.dlq.Write(ctx, c.topicName, c.sub.ID, rawValue, attempts, reason); err != nil {
		slog.Error("delivery: failed to write to DLQ",
			slog.String("subscription_id", c.sub.ID),
			slog.String("error", err.Error()))
		return
	}
	c.metrics.DLQTotal.WithLabelValues(c.sub.ID).Inc()
	slog.Info("delivery: event routed to DLQ",
		slog.String("subscription_id", c.sub.ID),
		slog.String("reason", reason))
}

// matchesFilter returns true if all filter key/value pairs match the event attributes.
// An empty filter matches everything.
func matchesFilter(attributes, filter map[string]string) bool {
	for k, v := range filter {
		if attributes[k] != v {
			return false
		}
	}
	return true
}
