package admin

import (
	"fmt"
	"strings"

	"pubsub-router/internal/core"
)

type TopicCreateRequest struct {
	Name           string `json:"name"`
	Partitions     int    `json:"partitions"`
	RetentionHours int    `json:"retention_hours"`
}

type SubscriptionCreateRequest struct {
	Name                   string            `json:"name"`
	TopicID                string            `json:"topic_id"`
	Filter                 map[string]string `json:"filter"`
	TargetEndpoint         string            `json:"target_endpoint"`
	TargetMethod           string            `json:"target_method"`
	RetryMaxAttempts       *int              `json:"retry_max_attempts"`
	RetryInitialBackoffMs  *int              `json:"retry_initial_backoff_ms"`
	RetryMaxBackoffMs      *int              `json:"retry_max_backoff_ms"`
	RetryBackoffMultiplier *float64          `json:"retry_backoff_multiplier"`
	DLQEnabled             *bool             `json:"dlq_enabled"`
	Enabled                *bool             `json:"enabled"`
}

func ValidateTopicCreate(req TopicCreateRequest) map[string]string {
	errs := make(map[string]string)
	if err := core.ValidateTopicName(req.Name); err != nil {
		errs["name"] = err.Error()
	}
	if req.Partitions < 0 {
		errs["partitions"] = "partitions must be non-negative"
	}
	if req.RetentionHours < 0 {
		errs["retention_hours"] = "retention_hours must be non-negative"
	}
	return errs
}

func ValidateSubscriptionCreate(req SubscriptionCreateRequest) map[string]string {
	errs := make(map[string]string)
	if err := core.ValidateSubscriptionName(req.Name); err != nil {
		errs["name"] = err.Error()
	}
	if req.TopicID == "" {
		errs["topic_id"] = "topic_id is required"
	}
	if req.TargetEndpoint == "" {
		errs["target_endpoint"] = "target_endpoint is required"
	} else if !strings.HasPrefix(req.TargetEndpoint, "grpc://") && !strings.HasPrefix(req.TargetEndpoint, "grpcs://") {
		errs["target_endpoint"] = "target_endpoint must use grpc:// or grpcs:// scheme"
	}
	if req.TargetMethod == "" {
		errs["target_method"] = "target_method is required"
	}
	validateRetryFields(req.RetryMaxAttempts, req.RetryInitialBackoffMs, req.RetryMaxBackoffMs, req.RetryBackoffMultiplier, errs)
	validateFilter(req.Filter, errs)
	return errs
}

func ValidateSubscriptionPatch(patch map[string]any) map[string]string {
	errs := make(map[string]string)
	if _, ok := patch["name"]; ok {
		errs["name"] = "name is immutable"
	}
	if _, ok := patch["topic_id"]; ok {
		errs["topic_id"] = "topic_id is immutable"
	}
	if v, ok := patch["target_endpoint"]; ok {
		s, _ := v.(string)
		if s == "" {
			errs["target_endpoint"] = "target_endpoint cannot be empty"
		} else if !strings.HasPrefix(s, "grpc://") && !strings.HasPrefix(s, "grpcs://") {
			errs["target_endpoint"] = "target_endpoint must use grpc:// or grpcs:// scheme"
		}
	}
	if v, ok := patch["target_method"]; ok {
		s, _ := v.(string)
		if s == "" {
			errs["target_method"] = "target_method cannot be empty"
		}
	}

	var retryMax, retryInitial, retryMaxBack *int
	var retryMult *float64
	if v, ok := patch["retry_max_attempts"]; ok {
		n := toInt(v)
		retryMax = &n
	}
	if v, ok := patch["retry_initial_backoff_ms"]; ok {
		n := toInt(v)
		retryInitial = &n
	}
	if v, ok := patch["retry_max_backoff_ms"]; ok {
		n := toInt(v)
		retryMaxBack = &n
	}
	if v, ok := patch["retry_backoff_multiplier"]; ok {
		n := toFloat(v)
		retryMult = &n
	}
	validateRetryFields(retryMax, retryInitial, retryMaxBack, retryMult, errs)

	if v, ok := patch["filter"]; ok {
		if m, ok := v.(map[string]any); ok {
			strMap := make(map[string]string, len(m))
			for k, val := range m {
				strMap[k], _ = val.(string)
			}
			validateFilter(strMap, errs)
		}
	}

	return errs
}

func validateRetryFields(maxAttempts, initialBackoff, maxBackoff *int, multiplier *float64, errs map[string]string) {
	if maxAttempts != nil {
		if *maxAttempts < 1 || *maxAttempts > 20 {
			errs["retry_max_attempts"] = "must be between 1 and 20"
		}
	}
	if initialBackoff != nil {
		if *initialBackoff < 100 || *initialBackoff > 60000 {
			errs["retry_initial_backoff_ms"] = "must be between 100 and 60000"
		}
	}
	if maxBackoff != nil {
		if *maxBackoff > 300000 {
			errs["retry_max_backoff_ms"] = "must be at most 300000"
		}
		if initialBackoff != nil && *maxBackoff < *initialBackoff {
			errs["retry_max_backoff_ms"] = "must be >= retry_initial_backoff_ms"
		}
	}
	if multiplier != nil {
		if *multiplier < 1.0 || *multiplier > 10.0 {
			errs["retry_backoff_multiplier"] = "must be between 1.0 and 10.0"
		}
	}
}

func validateFilter(filter map[string]string, errs map[string]string) {
	if len(filter) > 10 {
		errs["filter"] = "filter cannot exceed 10 entries"
		return
	}
	for k, v := range filter {
		if k == "" || len(k) > 64 {
			errs["filter"] = fmt.Sprintf("filter key %q must be 1-64 chars", k)
			return
		}
		if v == "" || len(v) > 64 {
			errs["filter"] = fmt.Sprintf("filter value for key %q must be 1-64 chars", k)
			return
		}
	}
}
