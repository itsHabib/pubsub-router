package admin

import (
	"context"
	"fmt"
	"strings"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

const kafkaTopicPrefix = "pubsub."

type KafkaAdmin struct {
	admin *kadm.Client
	cl    *kgo.Client
}

func NewKafkaAdmin(brokers []string) (*KafkaAdmin, error) {
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}
	admin := kadm.NewClient(cl)
	return &KafkaAdmin{admin: admin, cl: cl}, nil
}

func (k *KafkaAdmin) CreateTopic(ctx context.Context, name string, partitions int, retentionMs int64) error {
	topicName := kafkaTopicPrefix + name
	resp, err := k.admin.CreateTopics(ctx, int32(partitions), int16(1),
		map[string]*string{
			"retention.ms": strPtr(fmt.Sprintf("%d", retentionMs)),
		},
		topicName,
	)
	if err != nil {
		return fmt.Errorf("create kafka topic %q: %w", topicName, err)
	}
	for _, t := range resp.Sorted() {
		if t.Err != nil {
			return fmt.Errorf("create kafka topic %q: %w", topicName, t.Err)
		}
	}
	return nil
}

func (k *KafkaAdmin) DeleteTopic(ctx context.Context, name string) error {
	topicName := kafkaTopicPrefix + name
	resp, err := k.admin.DeleteTopics(ctx, topicName)
	if err != nil {
		return fmt.Errorf("delete kafka topic %q: %w", topicName, err)
	}
	for _, t := range resp.Sorted() {
		if t.Err != nil {
			return fmt.Errorf("delete kafka topic %q: %w", topicName, t.Err)
		}
	}
	return nil
}

func (k *KafkaAdmin) Close() {
	k.cl.Close()
}

func ParseBrokers(brokers string) []string {
	return strings.Split(brokers, ",")
}

func strPtr(s string) *string {
	return &s
}
