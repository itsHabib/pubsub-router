package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"pubsub-router/tests/loadtest/internal/collector"
	"pubsub-router/tests/loadtest/internal/generator"
	"pubsub-router/tests/loadtest/internal/publisher"
	"pubsub-router/tests/loadtest/internal/results"
	"pubsub-router/tests/loadtest/internal/setup"
)

func main() {
	var (
		mode             = flag.String("mode", "publish-only", "Test mode: publish-only | e2e | backlog-drain")
		ingestURL        = flag.String("ingest-url", "http://localhost:8081", "Ingest service URL")
		deliveryURL      = flag.String("delivery-url", "", "Delivery service URL (default: derived from --ingest-url)")
		adminURL         = flag.String("admin-url", "http://localhost:8080", "Admin service URL")
		receiverURL      = flag.String("receiver-url", "http://localhost:50052", "Fake receiver HTTP URL")
		receiverGRPCAddr = flag.String("receiver-grpc-addr", "localhost:50051", "gRPC address for fake-receiver")
		topic            = flag.String("topic", "loadtest", "Topic name to publish to")
		rate             = flag.Int("rate", 1000, "Target events/second")
		duration         = flag.Duration("duration", 60*time.Second, "Test duration (max: 60m)")
		payloadSize      = flag.Int("payload-size", 1024, "Payload size in bytes")
		keyCardinality   = flag.Int("key-cardinality", 100, "Number of distinct partition keys")
		concurrency      = flag.Int("concurrency", 10, "Number of concurrent publish goroutines (max: 100)")
		subscriptions    = flag.Int("subscriptions", 1, "Number of subscriptions for e2e/fanout tests")
		targetDelayMs    = flag.Int("target-delay-ms", 0, "Delay to configure on fake-receiver")
		targetFailPct    = flag.Int("target-fail-pct", 0, "Percentage of requests fake-receiver should fail")
		warmup           = flag.Duration("warmup", 5*time.Second, "Warmup period excluded from metrics")
		output           = flag.String("output", "", "Output file for JSON results (default: stdout)")
		soak             = flag.Bool("soak", false, "Enable soak checks (goroutine/memory leak detection)")
		setupFlag        = flag.Bool("setup", true, "Auto-create topic before test")
		teardownFlag     = flag.Bool("teardown", true, "Clean up topic after test")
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
			setup:          *setupFlag,
			teardown:       *teardownFlag,
		})
		os.Exit(exitCode)

	case "e2e":
		effectiveDeliveryURL := *deliveryURL
		if effectiveDeliveryURL == "" {
			effectiveDeliveryURL = buildDeliveryURL(*ingestURL)
		}
		exitCode := runE2E(e2eConfig{
			ingestURL:        *ingestURL,
			deliveryURL:      effectiveDeliveryURL,
			adminURL:         *adminURL,
			receiverURL:      *receiverURL,
			receiverGRPCAddr: *receiverGRPCAddr,
			topic:            *topic,
			rate:             *rate,
			duration:         *duration,
			payloadSize:      *payloadSize,
			keyCardinality:   *keyCardinality,
			concurrency:      *concurrency,
			subscriptions:    *subscriptions,
			targetDelayMs:    *targetDelayMs,
			targetFailPct:    *targetFailPct,
			warmup:           *warmup,
			output:           *output,
			soak:             *soak,
			setup:            *setupFlag,
			teardown:         *teardownFlag,
		})
		os.Exit(exitCode)

	case "backlog-drain":
		effectiveDrainDeliveryURL := *deliveryURL
		if effectiveDrainDeliveryURL == "" {
			effectiveDrainDeliveryURL = buildDeliveryURL(*ingestURL)
		}
		exitCode := runBacklogDrain(backlogDrainConfig{
			ingestURL:        *ingestURL,
			deliveryURL:      effectiveDrainDeliveryURL,
			adminURL:         *adminURL,
			receiverURL:      *receiverURL,
			receiverGRPCAddr: *receiverGRPCAddr,
			topic:            *topic,
			rate:             *rate,
			duration:         *duration,
			payloadSize:      *payloadSize,
			keyCardinality:   *keyCardinality,
			concurrency:      *concurrency,
			targetDelayMs:    *targetDelayMs,
			output:           *output,
			setup:            *setupFlag,
			teardown:         *teardownFlag,
		})
		os.Exit(exitCode)

	default:
		fmt.Fprintf(os.Stderr, "error: unknown mode %q (valid: publish-only, e2e, backlog-drain)\n", *mode)
		os.Exit(1)
	}
}

// ---------------------------------------------------------------------------
// publish-only mode
// ---------------------------------------------------------------------------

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
	if err := writeResults(&res, cfg.output); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	if res.Verdict == "PASS" {
		return 0
	}
	return 1
}

// ---------------------------------------------------------------------------
// e2e mode
// ---------------------------------------------------------------------------

type e2eConfig struct {
	ingestURL        string
	deliveryURL      string
	adminURL         string
	receiverURL      string
	receiverGRPCAddr string
	topic            string
	rate             int
	duration         time.Duration
	payloadSize      int
	keyCardinality   int
	concurrency      int
	subscriptions    int
	targetDelayMs    int
	targetFailPct    int
	warmup           time.Duration
	output           string
	soak             bool
	setup            bool
	teardown         bool
}

func runE2E(cfg e2eConfig) int {
	runID := uuid.NewString()
	startedAt := time.Now().UTC()

	fmt.Printf("Starting e2e test: topic=%s rate=%d duration=%s subs=%d run_id=%s\n",
		cfg.topic, cfg.rate, cfg.duration, cfg.subscriptions, runID)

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

	// Build receiver config from flags
	rcvCfg := buildReceiverConfig(cfg.targetDelayMs, cfg.targetFailPct, cfg.rate, cfg.duration)

	// Step 1: Setup
	fixture := setup.NewFixture(cfg.adminURL, cfg.receiverURL)

	if cfg.setup {
		fmt.Println("Setting up topic, subscriptions, and fake-receiver...")
		grpcTarget := cfg.receiverGRPCAddr
		if !strings.HasPrefix(grpcTarget, "grpc://") && !strings.HasPrefix(grpcTarget, "grpcs://") {
			grpcTarget = "grpc://" + grpcTarget
		}
		if err := fixture.Create(cfg.topic, cfg.subscriptions, grpcTarget, rcvCfg); err != nil {
			fmt.Fprintf(os.Stderr, "error: setup failed: %v\n", err)
			return 1
		}
		fmt.Printf("Created topic: id=%s\n", fixture.TopicID())
		for i, subID := range fixture.SubscriptionIDs() {
			fmt.Printf("Created subscription %d: id=%s\n", i, subID)
		}

		// Wait for delivery service to discover subscriptions (2 config poll cycles)
		fmt.Println("Waiting 10s for delivery service to discover subscriptions...")
		select {
		case <-ctx.Done():
			fmt.Println("Interrupted during setup wait")
			teardownFixture(fixture, cfg.teardown)
			return 1
		case <-time.After(10 * time.Second):
		}
	}

	// Ensure teardown runs even on early exit
	defer teardownFixture(fixture, cfg.teardown)

	// Determine if soak mode is active
	soakMode := cfg.soak || cfg.duration >= 25*time.Minute

	// Soak mode: scrape initial goroutine count and memory
	deliveryURL := cfg.deliveryURL
	var initialGoroutines, initialMemoryBytes float64
	if soakMode {
		fmt.Println("Soak mode: scraping initial goroutine count and memory...")
		ig, im, err := scrapeResourceMetrics(cfg.ingestURL, deliveryURL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to scrape initial soak metrics: %v\n", err)
		} else {
			initialGoroutines = ig
			initialMemoryBytes = im
			fmt.Printf("Soak baseline: goroutines=%.0f memory=%.0fMB\n",
				initialGoroutines, initialMemoryBytes/(1024*1024))
		}
	}

	// Create event factory
	factory := generator.NewEventFactory(generator.Config{
		RunID:          runID,
		Topic:          cfg.topic,
		PayloadSize:    cfg.payloadSize,
		KeyCardinality: cfg.keyCardinality,
	})

	// Create publisher (warmup + measure are handled by publisher internally)
	pub := publisher.NewPublisher(publisher.Config{
		IngestURL:   cfg.ingestURL,
		Rate:        cfg.rate,
		Concurrency: cfg.concurrency,
		Warmup:      cfg.warmup,
	})

	// Steps 2+3: Warmup + Measure (publisher handles warmup internally)
	fmt.Println("Publishing events (warmup + measure)...")
	pubStats := pub.Run(ctx, factory, cfg.duration)
	fmt.Printf("Publishing complete: attempted=%d succeeded=%d failed=%d\n",
		pubStats.Attempted, pubStats.Succeeded, pubStats.Failed)
	if len(pubStats.Errors) > 0 {
		seen := make(map[string]int)
		for _, e := range pubStats.Errors {
			seen[e]++
		}
		fmt.Println("Top publish errors (sample):")
		shown := 0
		for msg, count := range seen {
			fmt.Printf("  [%d×] %s\n", count, msg)
			shown++
			if shown >= 5 {
				break
			}
		}
	}

	// Step 4: Drain -- wait for consumer lag to reach 0 for all subscriptions
	col := collector.NewCollector(cfg.ingestURL, deliveryURL)

	fmt.Println("Draining: waiting for consumer lag to reach 0...")
	drainCtx, drainCancel := context.WithTimeout(ctx, 60*time.Second)
	defer drainCancel()

	for _, subID := range fixture.SubscriptionIDs() {
		if err := col.WaitForLag(drainCtx, subID, 0, 2*time.Second); err != nil {
			fmt.Fprintf(os.Stderr, "warning: drain failed for subscription %s: %v\n", subID, err)
		}
	}
	fmt.Println("Drain complete")

	// Soak mode: scrape final goroutine count and memory, compute growth
	var memoryGrowthPct, goroutineGrowthPct float64
	if soakMode {
		fmt.Println("Soak mode: scraping final goroutine count and memory...")
		finalGoroutines, finalMemoryBytes, err := scrapeResourceMetrics(cfg.ingestURL, deliveryURL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to scrape final soak metrics: %v\n", err)
		} else {
			if initialGoroutines > 0 {
				goroutineGrowthPct = (finalGoroutines - initialGoroutines) / initialGoroutines * 100.0
			}
			if initialMemoryBytes > 0 {
				memoryGrowthPct = (finalMemoryBytes - initialMemoryBytes) / initialMemoryBytes * 100.0
			}
			fmt.Printf("Soak final: goroutines=%.0f (growth=%.1f%%) memory=%.0fMB (growth=%.1f%%)\n",
				finalGoroutines, goroutineGrowthPct,
				finalMemoryBytes/(1024*1024), memoryGrowthPct)
		}
	}

	// Step 5: Collect -- scrape Prometheus metrics + fake-receiver event count
	sysMetrics, err := col.Scrape()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to scrape metrics: %v\n", err)
	}

	receiverCount, err := fixture.ReceiverEventCount()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to get receiver event count: %v\n", err)
	}
	fmt.Printf("Fake-receiver delivered event count: %d\n", receiverCount)

	// Build evaluator inputs
	evalPubStats := results.PublishStats{
		Attempted: pubStats.Attempted,
		Succeeded: pubStats.Succeeded,
		Failed:    pubStats.Failed,
		Latencies: pubStats.Latencies,
	}

	// Sum delivery metrics across all subscriptions
	var totalDelivered, totalDLQ, totalRetries int64
	var maxLag float64
	for _, subID := range fixture.SubscriptionIDs() {
		totalDelivered += int64(sysMetrics.DeliverySuccessTotal[subID])
		totalDLQ += int64(sysMetrics.DeliveryDLQTotal[subID])
		totalRetries += int64(sysMetrics.DeliveryRetriesTotal[subID])
		if lag, ok := sysMetrics.ConsumerLag[subID]; ok && lag > maxLag {
			maxLag = lag
		}
	}

	evalSysMetrics := results.SystemMetrics{
		TotalDelivered:     totalDelivered,
		TotalDLQ:           totalDLQ,
		TotalRetries:       totalRetries,
		ConsumerLagFinal:   maxLag,
		IngestMemoryMB:     sysMetrics.IngestMemoryBytes / (1024 * 1024),
		DeliveryMemoryMB:   sysMetrics.DeliveryMemoryBytes / (1024 * 1024),
		MemoryGrowthPct:    memoryGrowthPct,
		GoroutineGrowthPct: goroutineGrowthPct,
	}

	runCfg := results.RunConfig{
		TestID:        runID,
		Mode:          "e2e",
		StartedAt:     startedAt,
		Duration:      cfg.duration,
		Rate:          cfg.rate,
		PayloadSize:   cfg.payloadSize,
		Concurrency:   cfg.concurrency,
		Subscriptions: cfg.subscriptions,
		TargetDelayMs: cfg.targetDelayMs,
		TargetFailPct: cfg.targetFailPct,
	}

	// Step 6: Evaluate
	var thresholds results.Thresholds
	if soakMode {
		thresholds = results.Thresholds{
			MinThroughput:         float64(cfg.rate) * 0.95,
			MaxIngestP95Ms:        25.0,
			MaxDeliveryP95Ms:      50.0,
			MaxErrorRatePct:       2.0,
			MaxConsumerLag:        100,
			MaxMemoryGrowthPct:    20.0,
			MaxGoroutineGrowthPct: 10.0,
		}
	} else {
		thresholds = results.Thresholds{
			MinThroughput:    float64(cfg.rate) * 0.95,
			MaxIngestP95Ms:   20.0,
			MaxDeliveryP95Ms: 50.0,
			MaxErrorRatePct:  1.0,
			MaxConsumerLag:   0,
		}
	}

	eval := results.NewEvaluator(thresholds)
	res := eval.Evaluate(evalPubStats, evalSysMetrics, runCfg)

	res.PrintSummary(os.Stdout)

	if err := writeResults(&res, cfg.output); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	// Step 7: Teardown is handled by deferred teardownFixture

	if res.Verdict == "PASS" {
		return 0
	}
	return 1
}

// ---------------------------------------------------------------------------
// backlog-drain mode
// ---------------------------------------------------------------------------

type backlogDrainConfig struct {
	ingestURL        string
	deliveryURL      string
	adminURL         string
	receiverURL      string
	receiverGRPCAddr string
	topic            string
	rate             int
	duration         time.Duration
	payloadSize      int
	keyCardinality   int
	concurrency      int
	targetDelayMs    int
	output           string
	setup            bool
	teardown         bool
}

func runBacklogDrain(cfg backlogDrainConfig) int {
	runID := uuid.NewString()
	startedAt := time.Now().UTC()

	totalEvents := int64(cfg.rate) * int64(cfg.duration.Seconds())
	fmt.Printf("Starting backlog-drain test: topic=%s pre-fill=%d events run_id=%s\n",
		cfg.topic, totalEvents, runID)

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

	// Build receiver config: success mode with optional delay
	rcvCfg := setup.ReceiverConfig{Mode: "success"}
	if cfg.targetDelayMs > 0 {
		rcvCfg = setup.ReceiverConfig{
			Mode:    "delay",
			DelayMs: cfg.targetDelayMs,
		}
	}

	// Step 1: Setup -- create topic + 1 subscription
	fixture := setup.NewFixture(cfg.adminURL, cfg.receiverURL)

	if cfg.setup {
		fmt.Println("Setting up topic and subscription...")
		grpcTarget := cfg.receiverGRPCAddr
		if !strings.HasPrefix(grpcTarget, "grpc://") && !strings.HasPrefix(grpcTarget, "grpcs://") {
			grpcTarget = "grpc://" + grpcTarget
		}
		if err := fixture.Create(cfg.topic, 1, grpcTarget, rcvCfg); err != nil {
			fmt.Fprintf(os.Stderr, "error: setup failed: %v\n", err)
			return 1
		}
		fmt.Printf("Created topic: id=%s  subscription: id=%s\n",
			fixture.TopicID(), fixture.SubscriptionIDs()[0])
	}

	defer teardownFixture(fixture, cfg.teardown)

	// Create event factory
	factory := generator.NewEventFactory(generator.Config{
		RunID:          runID,
		Topic:          cfg.topic,
		PayloadSize:    cfg.payloadSize,
		KeyCardinality: cfg.keyCardinality,
	})

	// Step 2: Pre-fill -- publish rate*duration events as fast as possible (no rate limit)
	fmt.Printf("Pre-filling %d events (no rate limiting)...\n", totalEvents)

	// Use maximum rate to pre-fill as fast as possible
	prefillPub := publisher.NewPublisher(publisher.Config{
		IngestURL:   cfg.ingestURL,
		Rate:        50000, // max rate, effectively no limit
		Concurrency: cfg.concurrency,
		Warmup:      0,
	})

	// Compute pre-fill duration: enough time to publish totalEvents at max rate
	// plus some buffer. We use a generous duration; publishing will stop once enough
	// events are sent. Since publisher runs for a fixed duration, we estimate:
	// at 50k/s, totalEvents/50000 seconds + 5s buffer.
	prefillDuration := time.Duration(float64(totalEvents)/50000.0*1.2+5) * time.Second

	// Print progress in background
	progressCtx, progressCancel := context.WithCancel(ctx)
	defer progressCancel()
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-progressCtx.Done():
				return
			case <-ticker.C:
				fmt.Println("  pre-fill in progress...")
			}
		}
	}()

	prefillStats := prefillPub.Run(ctx, factory, prefillDuration)
	progressCancel()
	fmt.Printf("Pre-fill complete: attempted=%d succeeded=%d failed=%d\n",
		prefillStats.Attempted, prefillStats.Succeeded, prefillStats.Failed)

	// Step 3: Measure drain -- record start time, wait for lag to reach 0
	fmt.Println("Measuring drain rate...")
	drainStart := time.Now()

	col := collector.NewCollector(cfg.ingestURL, cfg.deliveryURL)

	drainCtx, drainCancel := context.WithTimeout(ctx, 5*time.Minute)
	defer drainCancel()

	subID := fixture.SubscriptionIDs()[0]
	if err := col.WaitForLag(drainCtx, subID, 0, 2*time.Second); err != nil {
		fmt.Fprintf(os.Stderr, "warning: drain did not complete: %v\n", err)
	}

	drainElapsed := time.Since(drainStart)
	drainRate := float64(prefillStats.Succeeded) / drainElapsed.Seconds()
	fmt.Printf("Drain complete: elapsed=%s drain_rate=%.0f events/s\n", drainElapsed.Round(time.Millisecond), drainRate)

	// Steps 4-5: Collect
	sysMetrics, err := col.Scrape()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to scrape metrics: %v\n", err)
	}

	receiverCount, err := fixture.ReceiverEventCount()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to get receiver event count: %v\n", err)
	}
	fmt.Printf("Fake-receiver delivered event count: %d\n", receiverCount)

	// Build evaluator inputs
	evalPubStats := results.PublishStats{
		Attempted: prefillStats.Attempted,
		Succeeded: prefillStats.Succeeded,
		Failed:    prefillStats.Failed,
		Latencies: prefillStats.Latencies,
	}

	var totalDelivered, totalDLQ, totalRetries int64
	var maxLag float64
	for _, sid := range fixture.SubscriptionIDs() {
		totalDelivered += int64(sysMetrics.DeliverySuccessTotal[sid])
		totalDLQ += int64(sysMetrics.DeliveryDLQTotal[sid])
		totalRetries += int64(sysMetrics.DeliveryRetriesTotal[sid])
		if lag, ok := sysMetrics.ConsumerLag[sid]; ok && lag > maxLag {
			maxLag = lag
		}
	}

	evalSysMetrics := results.SystemMetrics{
		TotalDelivered:   totalDelivered,
		TotalDLQ:         totalDLQ,
		TotalRetries:     totalRetries,
		ConsumerLagFinal: maxLag,
		IngestMemoryMB:   sysMetrics.IngestMemoryBytes / (1024 * 1024),
		DeliveryMemoryMB: sysMetrics.DeliveryMemoryBytes / (1024 * 1024),
	}

	runCfg := results.RunConfig{
		TestID:        runID,
		Mode:          "backlog-drain",
		StartedAt:     startedAt,
		Duration:      drainElapsed,
		Rate:          cfg.rate,
		PayloadSize:   cfg.payloadSize,
		Concurrency:   cfg.concurrency,
		Subscriptions: 1,
		TargetDelayMs: cfg.targetDelayMs,
	}

	// Step 6: Evaluate -- use drain rate as the throughput target
	thresholds := results.Thresholds{
		MinThroughput:    float64(cfg.rate) * 0.95,
		MaxIngestP95Ms:   20.0,
		MaxDeliveryP95Ms: 50.0,
		MaxErrorRatePct:  1.0,
		MaxConsumerLag:   0,
	}

	eval := results.NewEvaluator(thresholds)
	res := eval.Evaluate(evalPubStats, evalSysMetrics, runCfg)

	res.PrintSummary(os.Stdout)
	fmt.Printf("Drain rate: %.0f events/s (elapsed: %s)\n", drainRate, drainElapsed.Round(time.Millisecond))

	if err := writeResults(&res, cfg.output); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	// Step 7: Teardown is handled by deferred teardownFixture

	if res.Verdict == "PASS" {
		return 0
	}
	return 1
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// scrapeResourceMetrics scrapes go_goroutines and process_resident_memory_bytes
// from ingest and delivery /metrics endpoints. Returns the max goroutine count
// and max memory bytes across both services.
func scrapeResourceMetrics(ingestURL, deliveryURL string) (goroutines, memoryBytes float64, err error) {
	client := &http.Client{Timeout: 10 * time.Second}

	type serviceResult struct {
		goroutines  float64
		memoryBytes float64
		err         error
	}

	scrape := func(baseURL string) serviceResult {
		resp, err := client.Get(baseURL + "/metrics")
		if err != nil {
			return serviceResult{err: fmt.Errorf("GET %s/metrics: %w", baseURL, err)}
		}
		defer resp.Body.Close()

		var gr, mem float64
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "#") {
				continue
			}
			if strings.HasPrefix(line, "go_goroutines ") {
				if v, e := strconv.ParseFloat(strings.TrimPrefix(line, "go_goroutines "), 64); e == nil {
					gr = v
				}
			}
			if strings.HasPrefix(line, "process_resident_memory_bytes ") {
				if v, e := strconv.ParseFloat(strings.TrimPrefix(line, "process_resident_memory_bytes "), 64); e == nil {
					mem = v
				}
			}
		}
		return serviceResult{goroutines: gr, memoryBytes: mem, err: scanner.Err()}
	}

	ingestRes := scrape(ingestURL)
	deliveryRes := scrape(deliveryURL)

	if ingestRes.err != nil && deliveryRes.err != nil {
		return 0, 0, fmt.Errorf("both scrapes failed: ingest=%v delivery=%v", ingestRes.err, deliveryRes.err)
	}

	// Take max across both services
	goroutines = ingestRes.goroutines
	if deliveryRes.goroutines > goroutines {
		goroutines = deliveryRes.goroutines
	}
	memoryBytes = ingestRes.memoryBytes
	if deliveryRes.memoryBytes > memoryBytes {
		memoryBytes = deliveryRes.memoryBytes
	}

	return goroutines, memoryBytes, nil
}

// buildReceiverConfig determines the fake-receiver configuration from CLI flags.
func buildReceiverConfig(delayMs, failPct, rate int, duration time.Duration) setup.ReceiverConfig {
	switch {
	case delayMs > 0:
		return setup.ReceiverConfig{
			Mode:    "delay",
			DelayMs: delayMs,
		}
	case failPct >= 100:
		return setup.ReceiverConfig{
			Mode: "always_fail",
		}
	case failPct > 0:
		// fail_first_n: calculate how many events to fail based on rate, duration, and pct
		totalExpected := int(float64(rate) * duration.Seconds())
		failCount := totalExpected * failPct / 100
		return setup.ReceiverConfig{
			Mode:      "fail_first_n",
			FailCount: failCount,
		}
	default:
		return setup.ReceiverConfig{
			Mode: "success",
		}
	}
}

// buildDeliveryURL derives the delivery service URL from the ingest URL by
// replacing port 8081 with 8082. If the ingest URL uses a different port,
// falls back to localhost:8082.
func buildDeliveryURL(ingestURL string) string {
	// Simple port replacement for the common case
	if len(ingestURL) > 4 && ingestURL[len(ingestURL)-4:] == "8081" {
		return ingestURL[:len(ingestURL)-4] + "8082"
	}
	return "http://localhost:8082"
}

// teardownFixture tears down the fixture (subscriptions, topic, receiver reset)
// if teardown is enabled.
func teardownFixture(f *setup.Fixture, doTeardown bool) {
	if !doTeardown || f.TopicID() == "" {
		return
	}
	fmt.Println("Tearing down fixture...")
	if err := f.Teardown(); err != nil {
		fmt.Fprintf(os.Stderr, "warning: teardown failed: %v\n", err)
	}
}

// writeResults writes JSON results to the given output path, or stdout if empty.
func writeResults(res *results.Results, outputPath string) error {
	var w io.Writer = os.Stdout
	if outputPath != "" {
		f, err := os.Create(outputPath)
		if err != nil {
			return fmt.Errorf("failed to create output file: %w", err)
		}
		defer f.Close()
		w = f
		fmt.Printf("Writing results to %s\n", outputPath)
	}
	if err := res.WriteJSON(w); err != nil {
		return fmt.Errorf("failed to write JSON results: %w", err)
	}
	return nil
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
