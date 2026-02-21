package ingest

import (
	"strings"
	"testing"

	"pubsub-router/internal/core"
)

func TestValidateEnvelope_Valid(t *testing.T) {
	env := &core.EventEnvelope{
		Type:   "order.created",
		Source: "orders-service",
	}
	errs := ValidateEnvelope(env, "orders")
	if errs != nil {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestValidateEnvelope_MissingTopic(t *testing.T) {
	env := &core.EventEnvelope{
		Type:   "order.created",
		Source: "orders-service",
	}
	errs := ValidateEnvelope(env, "")
	if errs == nil {
		t.Fatal("expected errors for missing topic")
	}
	if _, ok := errs["topic"]; !ok {
		t.Error("expected topic error")
	}
}

func TestValidateEnvelope_MissingType(t *testing.T) {
	env := &core.EventEnvelope{
		Source: "orders-service",
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for missing type")
	}
	if _, ok := errs["type"]; !ok {
		t.Error("expected type error")
	}
}

func TestValidateEnvelope_MissingSource(t *testing.T) {
	env := &core.EventEnvelope{
		Type: "order.created",
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for missing source")
	}
	if _, ok := errs["source"]; !ok {
		t.Error("expected source error")
	}
}

func TestValidateEnvelope_TypeTooLong(t *testing.T) {
	env := &core.EventEnvelope{
		Type:   strings.Repeat("a", 257),
		Source: "orders-service",
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for type too long")
	}
	if _, ok := errs["type"]; !ok {
		t.Error("expected type error")
	}
}

func TestValidateEnvelope_SourceTooLong(t *testing.T) {
	env := &core.EventEnvelope{
		Type:   "order.created",
		Source: strings.Repeat("a", 257),
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for source too long")
	}
	if _, ok := errs["source"]; !ok {
		t.Error("expected source error")
	}
}

func TestValidateEnvelope_SubjectTooLong(t *testing.T) {
	env := &core.EventEnvelope{
		Type:    "order.created",
		Source:  "orders-service",
		Subject: strings.Repeat("a", 257),
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for subject too long")
	}
	if _, ok := errs["subject"]; !ok {
		t.Error("expected subject error")
	}
}

func TestValidateEnvelope_PayloadTooLarge(t *testing.T) {
	env := &core.EventEnvelope{
		Type:    "order.created",
		Source:  "orders-service",
		Payload: make([]byte, core.MaxPayloadSize+1),
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for oversized payload")
	}
	if _, ok := errs["payload"]; !ok {
		t.Error("expected payload error")
	}
}

func TestValidateEnvelope_TooManyAttributes(t *testing.T) {
	attrs := make(map[string]string)
	for i := 0; i < 11; i++ {
		attrs[strings.Repeat("k", i+1)] = "v"
	}
	env := &core.EventEnvelope{
		Type:       "order.created",
		Source:     "orders-service",
		Attributes: attrs,
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for too many attributes")
	}
	if _, ok := errs["attributes"]; !ok {
		t.Error("expected attributes error")
	}
}

func TestValidateEnvelope_AttributeKeyTooLong(t *testing.T) {
	env := &core.EventEnvelope{
		Type:   "order.created",
		Source: "orders-service",
		Attributes: map[string]string{
			strings.Repeat("k", 65): "v",
		},
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for attribute key too long")
	}
	if _, ok := errs["attributes"]; !ok {
		t.Error("expected attributes error")
	}
}

func TestValidateEnvelope_ContentTypeTooLong(t *testing.T) {
	env := &core.EventEnvelope{
		Type:        "order.created",
		Source:      "orders-service",
		ContentType: strings.Repeat("a", 129),
	}
	errs := ValidateEnvelope(env, "orders")
	if errs == nil {
		t.Fatal("expected errors for content_type too long")
	}
	if _, ok := errs["content_type"]; !ok {
		t.Error("expected content_type error")
	}
}

func TestValidateEnvelope_MultipleErrors(t *testing.T) {
	env := &core.EventEnvelope{} // missing type and source
	errs := ValidateEnvelope(env, "")
	if errs == nil {
		t.Fatal("expected multiple errors")
	}
	if len(errs) < 3 {
		t.Errorf("expected at least 3 errors (topic, type, source), got %d", len(errs))
	}
}
