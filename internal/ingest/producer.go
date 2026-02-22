package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"pubsub-router/internal/core"

	"github.com/twmb/franz-go/pkg/kgo"
)

const kafkaTopicPrefix = "pubsub."

// EventProducer is the interface for publishing events to Kafka.
type EventProducer interface {
	Publish(ctx context.Context, topic string, envelope *core.EventEnvelope) (partition int32, offset int64, err error)
	Close()
}

// KafkaProducer is a synchronous Kafka producer using franz-go.
type KafkaProducer struct {
	client *kgo.Client
}

// NewKafkaProducer creates a new KafkaProducer connected to the given brokers.
func NewKafkaProducer(brokers []string) (*KafkaProducer, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerBatchCompression(kgo.NoCompression()),
		kgo.RecordDeliveryTimeout(10*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("creating kafka producer: %w", err)
	}
	return &KafkaProducer{client: client}, nil
}

// Publish produces an event envelope to the given topic synchronously.
func (p *KafkaProducer) Publish(ctx context.Context, topic string, envelope *core.EventEnvelope) (int32, int64, error) {
	value, err := json.Marshal(envelope)
	if err != nil {
		return 0, 0, fmt.Errorf("marshaling envelope: %w", err)
	}

	kafkaTopic := kafkaTopicPrefix + topic

	var key []byte
	if envelope.Subject != "" {
		key = []byte(envelope.Subject)
	}

	record := &kgo.Record{
		Topic: kafkaTopic,
		Key:   key,
		Value: value,
		Headers: []kgo.RecordHeader{
			{Key: "event-id", Value: []byte(envelope.ID)},
			{Key: "event-type", Value: []byte(envelope.Type)},
			{Key: "event-source", Value: []byte(envelope.Source)},
		},
	}

	result := p.client.ProduceSync(ctx, record)
	rec, err := result.First()
	if err != nil {
		return 0, 0, fmt.Errorf("producing to kafka: %w", err)
	}
	return rec.Partition, rec.Offset, nil
}

// Close shuts down the Kafka producer.
func (p *KafkaProducer) Close() {
	p.client.Close()
}
