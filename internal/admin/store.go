package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"pubsub-router/internal/core"
)

type Store struct {
	db *sql.DB
}

func OpenStore(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS topics (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			partitions INTEGER NOT NULL DEFAULT 6,
			retention_hours INTEGER NOT NULL DEFAULT 168,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS subscriptions (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			topic_id TEXT NOT NULL REFERENCES topics(id),
			filter TEXT NOT NULL DEFAULT '{}',
			target_endpoint TEXT NOT NULL,
			target_method TEXT NOT NULL,
			retry_max_attempts INTEGER NOT NULL DEFAULT 5,
			retry_initial_backoff_ms INTEGER NOT NULL DEFAULT 500,
			retry_max_backoff_ms INTEGER NOT NULL DEFAULT 30000,
			retry_backoff_multiplier REAL NOT NULL DEFAULT 2.0,
			dlq_enabled INTEGER NOT NULL DEFAULT 1,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS config_meta (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			config_version INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		)`,
		`INSERT OR IGNORE INTO config_meta (id, config_version, updated_at) VALUES (1, 0, datetime('now'))`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt[:40], err)
		}
	}
	return nil
}

func (s *Store) CreateTopic(ctx context.Context, topic core.Topic) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO topics (id, name, partitions, retention_hours, created_at) VALUES (?, ?, ?, ?, ?)`,
		topic.ID, topic.Name, topic.Partitions, topic.RetentionHours, topic.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert topic: %w", err)
	}
	return nil
}

func (s *Store) ListTopics(ctx context.Context) ([]core.Topic, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, partitions, retention_hours, created_at FROM topics ORDER BY created_at`)
	if err != nil {
		return nil, fmt.Errorf("query topics: %w", err)
	}
	defer rows.Close()

	var topics []core.Topic
	for rows.Next() {
		var t core.Topic
		var createdAt string
		if err := rows.Scan(&t.ID, &t.Name, &t.Partitions, &t.RetentionHours, &createdAt); err != nil {
			return nil, fmt.Errorf("scan topic: %w", err)
		}
		t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		topics = append(topics, t)
	}
	return topics, rows.Err()
}

func (s *Store) GetTopic(ctx context.Context, id string) (*core.Topic, error) {
	var t core.Topic
	var createdAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, partitions, retention_hours, created_at FROM topics WHERE id = ?`, id,
	).Scan(&t.ID, &t.Name, &t.Partitions, &t.RetentionHours, &createdAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get topic: %w", err)
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return &t, nil
}

func (s *Store) DeleteTopic(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM topics WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete topic: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) TopicHasSubscriptions(ctx context.Context, topicID string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM subscriptions WHERE topic_id = ?`, topicID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("count subscriptions: %w", err)
	}
	return count > 0, nil
}

func (s *Store) CreateSubscription(ctx context.Context, sub core.Subscription) error {
	filterJSON, err := json.Marshal(sub.Filter)
	if err != nil {
		return fmt.Errorf("marshal filter: %w", err)
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO subscriptions (id, name, topic_id, filter, target_endpoint, target_method,
			retry_max_attempts, retry_initial_backoff_ms, retry_max_backoff_ms, retry_backoff_multiplier,
			dlq_enabled, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sub.ID, sub.Name, sub.TopicID, string(filterJSON), sub.TargetEndpoint, sub.TargetMethod,
		sub.RetryMaxAttempts, sub.RetryInitialBackoffMs, sub.RetryMaxBackoffMs, sub.RetryBackoffMultiplier,
		boolToInt(sub.DLQEnabled), boolToInt(sub.Enabled),
		sub.CreatedAt.Format(time.RFC3339), sub.UpdatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert subscription: %w", err)
	}
	return nil
}

func (s *Store) ListSubscriptions(ctx context.Context, topicID string) ([]core.Subscription, error) {
	var rows *sql.Rows
	var err error
	if topicID != "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, name, topic_id, filter, target_endpoint, target_method,
				retry_max_attempts, retry_initial_backoff_ms, retry_max_backoff_ms, retry_backoff_multiplier,
				dlq_enabled, enabled, created_at, updated_at
			FROM subscriptions WHERE topic_id = ? ORDER BY created_at`, topicID)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, name, topic_id, filter, target_endpoint, target_method,
				retry_max_attempts, retry_initial_backoff_ms, retry_max_backoff_ms, retry_backoff_multiplier,
				dlq_enabled, enabled, created_at, updated_at
			FROM subscriptions ORDER BY created_at`)
	}
	if err != nil {
		return nil, fmt.Errorf("query subscriptions: %w", err)
	}
	defer rows.Close()

	var subs []core.Subscription
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}
	return subs, rows.Err()
}

func (s *Store) GetSubscription(ctx context.Context, id string) (*core.Subscription, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, topic_id, filter, target_endpoint, target_method,
			retry_max_attempts, retry_initial_backoff_ms, retry_max_backoff_ms, retry_backoff_multiplier,
			dlq_enabled, enabled, created_at, updated_at
		FROM subscriptions WHERE id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("get subscription: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		return nil, nil
	}
	sub, err := scanSubscription(rows)
	if err != nil {
		return nil, err
	}
	return &sub, nil
}

func (s *Store) UpdateSubscription(ctx context.Context, id string, patch map[string]any) (*core.Subscription, error) {
	existing, err := s.GetSubscription(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}

	if v, ok := patch["filter"]; ok {
		if m, ok := v.(map[string]string); ok {
			existing.Filter = m
		}
	}
	if v, ok := patch["target_endpoint"]; ok {
		existing.TargetEndpoint = v.(string)
	}
	if v, ok := patch["target_method"]; ok {
		existing.TargetMethod = v.(string)
	}
	if v, ok := patch["retry_max_attempts"]; ok {
		existing.RetryMaxAttempts = toInt(v)
	}
	if v, ok := patch["retry_initial_backoff_ms"]; ok {
		existing.RetryInitialBackoffMs = toInt(v)
	}
	if v, ok := patch["retry_max_backoff_ms"]; ok {
		existing.RetryMaxBackoffMs = toInt(v)
	}
	if v, ok := patch["retry_backoff_multiplier"]; ok {
		existing.RetryBackoffMultiplier = toFloat(v)
	}
	if v, ok := patch["dlq_enabled"]; ok {
		existing.DLQEnabled = v.(bool)
	}
	if v, ok := patch["enabled"]; ok {
		existing.Enabled = v.(bool)
	}

	existing.UpdatedAt = time.Now().UTC()

	filterJSON, _ := json.Marshal(existing.Filter)
	_, err = s.db.ExecContext(ctx,
		`UPDATE subscriptions SET filter=?, target_endpoint=?, target_method=?,
			retry_max_attempts=?, retry_initial_backoff_ms=?, retry_max_backoff_ms=?,
			retry_backoff_multiplier=?, dlq_enabled=?, enabled=?, updated_at=?
		WHERE id=?`,
		string(filterJSON), existing.TargetEndpoint, existing.TargetMethod,
		existing.RetryMaxAttempts, existing.RetryInitialBackoffMs, existing.RetryMaxBackoffMs,
		existing.RetryBackoffMultiplier, boolToInt(existing.DLQEnabled), boolToInt(existing.Enabled),
		existing.UpdatedAt.Format(time.RFC3339), id,
	)
	if err != nil {
		return nil, fmt.Errorf("update subscription: %w", err)
	}
	return existing, nil
}

func (s *Store) DeleteSubscription(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM subscriptions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete subscription: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) IncrConfigVersion(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE config_meta SET config_version = config_version + 1, updated_at = ? WHERE id = 1`,
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("incr config version: %w", err)
	}
	return nil
}

func (s *Store) GetConfigVersion(ctx context.Context) (int64, time.Time, error) {
	var version int64
	var updatedAt string
	err := s.db.QueryRowContext(ctx, `SELECT config_version, updated_at FROM config_meta WHERE id = 1`).
		Scan(&version, &updatedAt)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("get config version: %w", err)
	}
	t, _ := time.Parse(time.RFC3339, updatedAt)
	return version, t, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanSubscription(row scannable) (core.Subscription, error) {
	var sub core.Subscription
	var filterJSON string
	var dlqEnabled, enabled int
	var createdAt, updatedAt string

	err := row.Scan(
		&sub.ID, &sub.Name, &sub.TopicID, &filterJSON,
		&sub.TargetEndpoint, &sub.TargetMethod,
		&sub.RetryMaxAttempts, &sub.RetryInitialBackoffMs, &sub.RetryMaxBackoffMs, &sub.RetryBackoffMultiplier,
		&dlqEnabled, &enabled, &createdAt, &updatedAt,
	)
	if err != nil {
		return sub, fmt.Errorf("scan subscription: %w", err)
	}
	sub.DLQEnabled = dlqEnabled != 0
	sub.Enabled = enabled != 0
	sub.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	sub.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	_ = json.Unmarshal([]byte(filterJSON), &sub.Filter)
	return sub, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case int64:
		return int(n)
	default:
		return 0
	}
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	default:
		return 0
	}
}
