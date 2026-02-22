package generator

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"pubsub-router/internal/core"
)

// Config controls event generation behavior.
type Config struct {
	RunID          string // fixed per test run (UUIDv4), set in attributes["run_id"]
	Topic          string // fixed per test run
	PayloadSize    int    // bytes, default 1024
	KeyCardinality int    // number of distinct subject keys, default 100
}

// EventFactory generates EventEnvelope structs for load testing.
type EventFactory struct {
	cfg     Config
	payload []byte
}

// NewEventFactory creates a new EventFactory with the given config.
// It applies defaults for zero-value fields and pre-generates a random payload.
func NewEventFactory(cfg Config) *EventFactory {
	if cfg.PayloadSize <= 0 {
		cfg.PayloadSize = 1024
	}
	if cfg.KeyCardinality <= 0 {
		cfg.KeyCardinality = 100
	}
	if cfg.RunID == "" {
		cfg.RunID = uuid.NewString()
	}

	payload := make([]byte, cfg.PayloadSize)
	rand.Read(payload)

	return &EventFactory{
		cfg:     cfg,
		payload: payload,
	}
}

// Generate creates a new EventEnvelope with randomized id and subject.
func (f *EventFactory) Generate() *core.EventEnvelope {
	n, _ := rand.Int(rand.Reader, big.NewInt(int64(f.cfg.KeyCardinality)))
	keyIndex := int(n.Int64())

	// Copy payload so each event has its own slice
	p := make([]byte, len(f.payload))
	copy(p, f.payload)

	return &core.EventEnvelope{
		ID:      uuid.NewString(),
		Type:    "loadtest.event",
		Source:  "loadgen",
		Subject: fmt.Sprintf("key-%d", keyIndex),
		Time:    time.Now().UTC(),
		Attributes: map[string]string{
			"env":    "loadtest",
			"run_id": f.cfg.RunID,
		},
		Payload:     p,
		ContentType: "application/octet-stream",
	}
}

// Topic returns the configured topic.
func (f *EventFactory) Topic() string {
	return f.cfg.Topic
}
