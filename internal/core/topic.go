package core

import (
	"fmt"
	"regexp"
	"time"
)

var topicNameRegex = regexp.MustCompile(`^[a-z][a-z0-9-]{2,127}$`)

type Topic struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Partitions     int       `json:"partitions"`
	RetentionHours int       `json:"retention_hours"`
	CreatedAt      time.Time `json:"created_at"`
}

func ValidateTopicName(name string) error {
	if !topicNameRegex.MatchString(name) {
		return fmt.Errorf("topic name must match ^[a-z][a-z0-9-]{2,127}$")
	}
	return nil
}
