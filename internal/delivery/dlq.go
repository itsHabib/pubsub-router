package delivery

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	dlqTopicSuffix  = ".dlq."
	dlqRetentionMs  = 7 * 24 * 60 * 60 * 1000 // 7 days
	kafkaTopicPrefix = "pubsub."
)

// DLQWriter produces failed events to dead-letter queue topics.
type DLQWriter struct {
	client        *kgo.Client
	admin         *kadm.Client
	createdTopics map[string]bool
}

// NewDLQWriter creates a DLQWriter connected to the given Kafka brokers.
func NewDLQWriter(brokers []string) (*DLQWriter, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
	)
	if err != nil {
		return nil, fmt.Errorf("creating dlq kafka client: %w", err)
	}
	return &DLQWriter{
		client:        client,
		admin:         kadm.NewClient(client),
		createdTopics: make(map[string]bool),
	}, nil
}

// Write sends a failed event to the DLQ topic for the given subscription.
// The DLQ topic name is: pubsub.<topicName>.dlq.<subID>
// It auto-creates the topic if it does not exist.
func (w *DLQWriter) Write(ctx context.Context, topicName, subID string, value []byte, attempts int, reason string) error {
	dlqTopic := kafkaTopicPrefix + topicName + dlqTopicSuffix + subID

	if !w.createdTopics[dlqTopic] {
		if err := w.ensureTopic(ctx, dlqTopic); err != nil {
			slog.Warn("failed to ensure dlq topic exists", slog.String("topic", dlqTopic), slog.String("error", err.Error()))
			// Continue anyway — produce may still work if topic auto-creation is on.
		}
		w.createdTopics[dlqTopic] = true
	}

	record := &kgo.Record{
		Topic: dlqTopic,
		Value: value,
		Headers: []kgo.RecordHeader{
			{Key: "dlq-reason", Value: []byte(reason)},
			{Key: "dlq-attempts", Value: []byte(strconv.Itoa(attempts))},
			{Key: "dlq-subscription-id", Value: []byte(subID)},
			{Key: "dlq-timestamp", Value: []byte(time.Now().UTC().Format(time.RFC3339))},
		},
	}

	result := w.client.ProduceSync(ctx, record)
	_, err := result.First()
	if err != nil {
		return fmt.Errorf("producing to dlq topic %q: %w", dlqTopic, err)
	}
	return nil
}

// Close shuts down the DLQ Kafka client.
func (w *DLQWriter) Close() {
	w.client.Close()
}

func (w *DLQWriter) ensureTopic(ctx context.Context, topic string) error {
	retentionMs := strconv.FormatInt(dlqRetentionMs, 10)
	resp, err := w.admin.CreateTopics(ctx, 1, 1,
		map[string]*string{"retention.ms": &retentionMs},
		topic,
	)
	if err != nil {
		return fmt.Errorf("create dlq topic %q: %w", topic, err)
	}
	for _, t := range resp.Sorted() {
		if t.Err != nil {
			// TOPIC_ALREADY_EXISTS is fine.
			if t.ErrMessage == "TOPIC_ALREADY_EXISTS" {
				return nil
			}
			// Check by err message substring or use kadm error types.
			// For safety, log and continue.
			slog.Debug("dlq topic create response", slog.String("topic", topic), slog.String("err", t.Err.Error()))
		}
	}
	return nil
}
