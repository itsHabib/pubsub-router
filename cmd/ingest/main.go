package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"pubsub-router/internal/config"
	"pubsub-router/internal/ingest"
	"pubsub-router/internal/metrics"
)

func main() {
	cfg := config.Load()

	slog.Info("starting ingest service", slog.String("addr", cfg.IngestAddr))

	// Create Kafka producer
	brokers := strings.Split(cfg.KafkaBrokers, ",")
	producer, err := ingest.NewKafkaProducer(brokers)
	if err != nil {
		slog.Error("failed to create kafka producer", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer producer.Close()

	// Create topic cache poller
	pollInterval := time.Duration(cfg.ConfigPollIntervalSeconds) * time.Second
	topicCache := ingest.NewTopicCache(cfg.AdminServiceURL, pollInterval)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go topicCache.Start(ctx)

	// Create prometheus registry
	registry := metrics.NewRegistry()

	// Create ingest server
	server := ingest.NewServer(producer, topicCache, registry)

	mux := http.NewServeMux()
	server.RegisterRoutes(mux)

	if cfg.PProfEnabled {
		mux.HandleFunc("GET /debug/pprof/", pprof.Index)
		mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
		slog.Info("pprof endpoints enabled")
	}

	httpServer := &http.Server{
		Addr:    cfg.IngestAddr,
		Handler: mux,
	}

	// Graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		slog.Info("shutting down ingest service")
		cancel()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		httpServer.Shutdown(shutdownCtx)
	}()

	slog.Info("ingest service listening", slog.String("addr", cfg.IngestAddr))
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("http server error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
