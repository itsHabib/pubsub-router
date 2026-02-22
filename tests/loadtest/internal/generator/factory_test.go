package generator

import (
	"fmt"
	"strings"
	"testing"
)

func TestGenerate_FixedFields(t *testing.T) {
	f := NewEventFactory(Config{
		RunID:          "test-run-id",
		Topic:          "test-topic",
		PayloadSize:    512,
		KeyCardinality: 50,
	})

	e := f.Generate()

	if e.Type != "loadtest.event" {
		t.Errorf("expected type %q, got %q", "loadtest.event", e.Type)
	}
	if e.Source != "loadgen" {
		t.Errorf("expected source %q, got %q", "loadgen", e.Source)
	}
	if e.ContentType != "application/octet-stream" {
		t.Errorf("expected content_type %q, got %q", "application/octet-stream", e.ContentType)
	}
	if e.ID == "" {
		t.Error("expected non-empty ID")
	}
	if e.Time.IsZero() {
		t.Error("expected non-zero time")
	}
}

func TestGenerate_PayloadSize(t *testing.T) {
	sizes := []int{256, 1024, 10240, 0}
	for _, size := range sizes {
		expected := size
		if expected <= 0 {
			expected = 1024 // default
		}
		t.Run(fmt.Sprintf("size_%d", size), func(t *testing.T) {
			f := NewEventFactory(Config{
				RunID:       "run-1",
				Topic:       "t",
				PayloadSize: size,
			})
			e := f.Generate()
			if len(e.Payload) != expected {
				t.Errorf("expected payload length %d, got %d", expected, len(e.Payload))
			}
		})
	}
}

func TestGenerate_SubjectKeyCardinality(t *testing.T) {
	cardinality := 10
	f := NewEventFactory(Config{
		RunID:          "run-1",
		Topic:          "t",
		KeyCardinality: cardinality,
	})

	for i := 0; i < 1000; i++ {
		e := f.Generate()
		if !strings.HasPrefix(e.Subject, "key-") {
			t.Fatalf("expected subject prefix %q, got %q", "key-", e.Subject)
		}
		var n int
		_, err := fmt.Sscanf(e.Subject, "key-%d", &n)
		if err != nil {
			t.Fatalf("could not parse subject %q: %v", e.Subject, err)
		}
		if n < 0 || n >= cardinality {
			t.Fatalf("subject key %d out of range [0, %d)", n, cardinality)
		}
	}
}

func TestGenerate_RunIDAttribute(t *testing.T) {
	runID := "my-unique-run-id"
	f := NewEventFactory(Config{
		RunID: runID,
		Topic: "t",
	})

	e := f.Generate()
	if e.Attributes["run_id"] != runID {
		t.Errorf("expected run_id attribute %q, got %q", runID, e.Attributes["run_id"])
	}
	if e.Attributes["env"] != "loadtest" {
		t.Errorf("expected env attribute %q, got %q", "loadtest", e.Attributes["env"])
	}
}

func TestGenerate_UniqueIDs(t *testing.T) {
	f := NewEventFactory(Config{
		RunID: "run-1",
		Topic: "t",
	})

	ids := make(map[string]bool)
	for i := 0; i < 100; i++ {
		e := f.Generate()
		if ids[e.ID] {
			t.Fatalf("duplicate ID %q on iteration %d", e.ID, i)
		}
		ids[e.ID] = true
	}
}

func TestGenerate_DefaultConfig(t *testing.T) {
	f := NewEventFactory(Config{})

	e := f.Generate()
	if len(e.Payload) != 1024 {
		t.Errorf("expected default payload size 1024, got %d", len(e.Payload))
	}
	if e.Attributes["run_id"] == "" {
		t.Error("expected auto-generated run_id")
	}
}
