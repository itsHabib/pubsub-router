package ingest

import (
	"pubsub-router/internal/core"
)

// ValidateEnvelope validates the event envelope for ingest-specific checks.
// Returns a map of field-level errors, or nil if valid.
func ValidateEnvelope(envelope *core.EventEnvelope, topic string) map[string]string {
	errors := make(map[string]string)

	if topic == "" {
		errors["topic"] = "topic is required (query param or X-PubSub-Topic header)"
	}

	if envelope.Type == "" {
		errors["type"] = "required field is missing"
	} else if len(envelope.Type) > 256 {
		errors["type"] = "exceeds maximum length of 256 characters"
	}

	if envelope.Source == "" {
		errors["source"] = "required field is missing"
	} else if len(envelope.Source) > 256 {
		errors["source"] = "exceeds maximum length of 256 characters"
	}

	if len(envelope.Subject) > 256 {
		errors["subject"] = "exceeds maximum length of 256 characters"
	}

	if len(envelope.ContentType) > 128 {
		errors["content_type"] = "exceeds maximum length of 128 characters"
	}

	if len(envelope.Payload) > core.MaxPayloadSize {
		errors["payload"] = "exceeds maximum size of 1048576 bytes"
	}

	if len(envelope.Attributes) > core.MaxAttributes {
		errors["attributes"] = "cannot exceed 10 entries"
	} else {
		for k, v := range envelope.Attributes {
			if k == "" {
				errors["attributes"] = "keys must be non-empty"
				break
			}
			if v == "" {
				errors["attributes"] = "values must be non-empty"
				break
			}
			if len(k) > core.MaxAttributeKeyLen {
				errors["attributes"] = "key exceeds maximum length of 64 characters"
				break
			}
			if len(v) > core.MaxAttributeValLen {
				errors["attributes"] = "value exceeds maximum length of 64 characters"
				break
			}
		}
	}

	if len(errors) == 0 {
		return nil
	}
	return errors
}
