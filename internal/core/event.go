package core

import (
	"fmt"
	"time"
)

const (
	MaxPayloadSize    = 1048576 // 1 MB
	MaxAttributes     = 10
	MaxAttributeKeyLen = 64
	MaxAttributeValLen = 64
)

type EventEnvelope struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Source      string            `json:"source"`
	Subject     string            `json:"subject"`
	Time        time.Time         `json:"time"`
	Attributes  map[string]string `json:"attributes"`
	Payload     []byte            `json:"payload"`
	ContentType string            `json:"content_type"`
}

func (e *EventEnvelope) Validate() error {
	if e.Type == "" {
		return fmt.Errorf("type is required")
	}
	if e.Source == "" {
		return fmt.Errorf("source is required")
	}
	if len(e.Payload) > MaxPayloadSize {
		return fmt.Errorf("payload exceeds maximum size of %d bytes", MaxPayloadSize)
	}
	if len(e.Attributes) > MaxAttributes {
		return fmt.Errorf("attributes cannot exceed %d entries", MaxAttributes)
	}
	for k, v := range e.Attributes {
		if len(k) > MaxAttributeKeyLen {
			return fmt.Errorf("attribute key %q exceeds maximum length of %d", k, MaxAttributeKeyLen)
		}
		if len(v) > MaxAttributeValLen {
			return fmt.Errorf("attribute value for key %q exceeds maximum length of %d", k, MaxAttributeValLen)
		}
	}
	return nil
}
