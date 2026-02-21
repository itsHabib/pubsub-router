package core

import (
	"fmt"
	"regexp"
	"time"
)

var subscriptionNameRegex = regexp.MustCompile(`^[a-z][a-z0-9-]{2,127}$`)

type Subscription struct {
	ID                     string            `json:"id"`
	Name                   string            `json:"name"`
	TopicID                string            `json:"topic_id"`
	Filter                 map[string]string `json:"filter"`
	TargetEndpoint         string            `json:"target_endpoint"`
	TargetMethod           string            `json:"target_method"`
	RetryMaxAttempts       int               `json:"retry_max_attempts"`
	RetryInitialBackoffMs  int               `json:"retry_initial_backoff_ms"`
	RetryMaxBackoffMs      int               `json:"retry_max_backoff_ms"`
	RetryBackoffMultiplier float64           `json:"retry_backoff_multiplier"`
	DLQEnabled             bool              `json:"dlq_enabled"`
	Enabled                bool              `json:"enabled"`
	CreatedAt              time.Time         `json:"created_at"`
	UpdatedAt              time.Time         `json:"updated_at"`
}

func ValidateSubscriptionName(name string) error {
	if !subscriptionNameRegex.MatchString(name) {
		return fmt.Errorf("subscription name must match ^[a-z][a-z0-9-]{2,127}$")
	}
	return nil
}
