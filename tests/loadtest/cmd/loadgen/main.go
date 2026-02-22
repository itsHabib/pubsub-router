package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"pubsub-router/tests/loadtest/internal/collector"
	"pubsub-router/tests/loadtest/internal/generator"
	"pubsub-router/tests/loadtest/internal/publisher"
	"pubsub-router/tests/loadtest/internal/results"
)

func main() {
	var (
		mode           = flag.String("mode", "publish-only", "Test mode: publish-only | e2e | backlog-drain")
		ingestURL      = flag.String("ingest-url", "http://localhost:8081", "Ingest service URL")
		adminURL       = flag.String("admin-url", "http://localhost:8080", "Admin service URL")
		receiverURL    = flag.String("receiver-url", "http://localhost:50052", "Fake receiver HTTP URL")
		topic          = flag.String("topic", "loadtest", "Topic name to publish to")
		rate           = flag.Int("rate", 1000, "Target events/second")
		duration       = flag.Duration("duration", 60*time.Second, "Test duration (max: 60m)")
		payloadSize    = flag.Int("payload-size", 1024, "Payload size in bytes")
		keyCardinality = flag.Int("key-cardinality", 100, "Number of distinct partition keys")
		concurrency    = flag.Int("concurrency", 10, "Number of concurrent publish goroutines (max: 100)")
		subscriptions  = flag.Int("subscriptions", 1, "Number of subscriptions for e2e/fanout tests")
		targetDelayMs  = flag.Int("target-delay-ms", 0, "Delay to configure on fake-receiver")
		targetFailPct  = flag.Int("target-fail-pct", 0, "Percentage of requests fake-receiver should fail")
		warmup         = flag.Duration("warmup", 5*time.Second, "Warmup period excluded from metrics")
		output         = flag.String("output", "", "Output file for JSON results (default: stdout)")
		setup          = flag.Bool("setup", true, "Auto-create topic before test")
		teardown       = flag.Bool("teardown", true, "Clean up topic after test")
	)

	flag.Parse()

	// Safety validation
	if *duration > 60*time.Minute {
		fmt.Fprintf(os.Stderr, "error: duration %s exceeds maximum of 60m\n", *duration)
		os.Exit(1)
	}
	if *concurrency > 100 {
		*concurrency = 100
	}
	if *rate > 50000 {
		fmt.Fprintf(os.Stderr, "error: rate %d exceeds maximum of 50000 events/s\n", *rate)
		os.Exit(1)
	}
	if *payloadSize > 921600 {
		fmt.Fprintf(os.Stderr, "error: payload-size %d exceeds maximum of 921600 bytes (900KB)\n", *payloadSize)
		os.Exit(1)
	}

	switch *mode {
	case "publish-only":
		exitCode := runPublishOnly(publishOnlyConfig{
			ingestURL:      *ingestURL,
			adminURL:       *adminURL,
			topic:          *topic,
			rate:           *rate,
			duration:       *duration,
			payloadSize:    *payloadSize,
			keyCardinality: *keyCardinality,
			concurrency:    *concurrency,
			warmup:         *warmup,
			output:         *output,
			setup:          *setup,
			teardown:       *teardown,
		})
		os.Exit(exitCode)

	case "e2e", "backlog-drain":
		// Capture flags to silence unused warnings
		_ = receiverURL
		_ = subscriptions
		_ = targetDelayMs
		_ = targetFailPct
		fmt.Printf("mode %q not yet implemented\n", *mode)
		os.Exit(1)

	default:
		fmt.Fprintf(os.Stderr, "error: unknown mode %q (valid: publish-only, e2e, backlog-drain)\n", *mode)
		os.Exit(1)
	}
}

type publishOnlyConfig struct {
	ingestURL      string
	adminURL       string
	topic          string
	rate           int
	duration       time.Duration
	payloadSize    int
	keyCardinality int
	concurrency    int
	warmup         time.Duration
	output         string
	setup          bool
	teardown       bool
}

func runPublishOnly(cfg publishOnlyConfig) int {
	runID := uuid.NewString()
	startedAt := time.Now().UTC()

	fmt.Printf("Starting publish-only test: topic=%s rate=%d duration=%s run_id=%s\n",
		cfg.topic, cfg.rate, cfg.duration, runID)

	// Graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\nReceived interrupt, shutting down gracefully...")
		cancel()
	}()

	// Setup: create topic via Admin API
	var topicID string
	if cfg.setup {
		var err error
		topicID, err = createTopic(cfg.adminURL, cfg.topic)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: failed to create topic: %v\n", err)
			return 1
		}
		fmt.Printf("Created topic: id=%s\n", topicID)
	}

	// Ensure teardown runs even on early exit
	defer func() {
		if cfg.teardown && topicID != "" {
			fmt.Printf("Tearing down topic: id=%s\n", topicID)
			if err := deleteTopic(cfg.adminURL, topicID); err != nil {
				fmt.Fprintf(os.Stderr, "warning: failed to delete topic: %v\n", err)
			}
		}
	}()

	// Create event factory
	factory := generator.NewEventFactory(generator.Config{
		RunID:          runID,
		Topic:          cfg.topic,
		PayloadSize:    cfg.payloadSize,
		KeyCardinality: cfg.keyCardinality,
	})

	// Create publisher
	pub := publisher.NewPublisher(publisher.Config{
		IngestURL:   cfg.ingestURL,
		Rate:        cfg.rate,
		Concurrency: cfg.concurrency,
		Warmup:      cfg.warmup,
	})

	// Run publisher
	fmt.Println("Publishing events...")
	pubStats := pub.Run(ctx, factory, cfg.duration)
	fmt.Printf("Publishing complete: attempted=%d succeeded=%d failed=%d\n",
		pubStats.Attempted, pubStats.Succeeded, pubStats.Failed)

	// Scrape ingest metrics from Prometheus
	col := collector.NewCollector(cfg.ingestURL, "")
	sysMetrics, err := col.Scrape()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to scrape metrics: %v\n", err)
		// Continue with zero metrics rather than failing the entire run
	}

	// Convert publisher stats to evaluator format
	evalPubStats := results.PublishStats{
		Attempted: pubStats.Attempted,
		Succeeded: pubStats.Succeeded,
		Failed:    pubStats.Failed,
		Latencies: pubStats.Latencies,
	}

	// Convert collector metrics to evaluator format
	evalSysMetrics := results.SystemMetrics{
		IngestMemoryMB:   sysMetrics.IngestMemoryBytes / (1024 * 1024),
		DeliveryMemoryMB: sysMetrics.DeliveryMemoryBytes / (1024 * 1024),
	}

	// Build run config
	runCfg := results.RunConfig{
		TestID:      runID,
		Mode:        "publish-only",
		StartedAt:   startedAt,
		Duration:    cfg.duration,
		Rate:        cfg.rate,
		PayloadSize: cfg.payloadSize,
		Concurrency: cfg.concurrency,
	}

	// Default thresholds for publish-only mode
	thresholds := results.Thresholds{
		MinThroughput:    float64(cfg.rate) * 0.95,
		MaxIngestP95Ms:   20.0,
		MaxDeliveryP95Ms: 0,
		MaxErrorRatePct:  1.0,
		MaxConsumerLag:   0,
	}

	// Evaluate results
	eval := results.NewEvaluator(thresholds)
	res := eval.Evaluate(evalPubStats, evalSysMetrics, runCfg)

	// Print summary to stdout
	res.PrintSummary(os.Stdout)

	// Write JSON output
	var jsonWriter io.Writer = os.Stdout
	if cfg.output != "" {
		f, err := os.Create(cfg.output)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: failed to create output file: %v\n", err)
			return 1
		}
		defer f.Close()
		jsonWriter = f
		fmt.Printf("Writing results to %s\n", cfg.output)
	}

	if err := res.WriteJSON(jsonWriter); err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to write JSON results: %v\n", err)
		return 1
	}

	if res.Verdict == "PASS" {
		return 0
	}
	return 1
}

// createTopic creates a topic via the Admin API and returns its ID.
func createTopic(adminURL, name string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"name":            name,
		"partition_count": 6,
	})
	if err != nil {
		return "", err
	}

	resp, err := http.Post(adminURL+"/v1/admin/topics", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("POST /v1/admin/topics: status %d: %s", resp.StatusCode, respBody)
	}

	var result struct {
		Topic struct {
			ID string `json:"id"`
		} `json:"topic"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode topic response: %w", err)
	}
	return result.Topic.ID, nil
}

// deleteTopic deletes a topic via the Admin API.
func deleteTopic(adminURL, topicID string) error {
	req, err := http.NewRequest(http.MethodDelete, adminURL+"/v1/admin/topics/"+topicID, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("DELETE /v1/admin/topics/%s: status %d: %s", topicID, resp.StatusCode, body)
	}
	return nil
}
