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
	"pubsub-router/internal/delivery"
	"pubsub-router/internal/metrics"
)

func main() {
	cfg := config.Load()

	slog.Info("starting delivery service", slog.String("addr", cfg.DeliveryAddr))

	brokers := strings.Split(cfg.KafkaBrokers, ",")
	pollInterval := time.Duration(cfg.ConfigPollIntervalSeconds) * time.Second

	// Create shared gRPC connection pool.
	pool := delivery.NewGRPCPool()
	defer pool.Close()

	// Create DLQ writer.
	dlqWriter, err := delivery.NewDLQWriter(brokers)
	if err != nil {
		slog.Error("failed to create dlq writer", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer dlqWriter.Close()

	// Create Prometheus registry and metrics.
	registry := metrics.NewRegistry()
	m := delivery.NewMetrics(registry)

	// Create subscription cache.
	cache := delivery.NewSubscriptionCache(cfg.AdminServiceURL, pollInterval)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start cache polling.
	go cache.Start(ctx)

	// Create and start dispatcher.
	dispatcher, err := delivery.NewDispatcher(brokers, pool, dlqWriter, m, cache)
	if err != nil {
		slog.Error("failed to create dispatcher", slog.String("error", err.Error()))
		os.Exit(1)
	}
	dispatcher.Start(ctx)

	// Create HTTP server.
	server := delivery.NewServer(registry)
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
		Addr:    cfg.DeliveryAddr,
		Handler: mux,
	}

	// Graceful shutdown on SIGINT/SIGTERM.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		slog.Info("shutting down delivery service")
		cancel()
		dispatcher.Stop()

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		httpServer.Shutdown(shutdownCtx)
	}()

	slog.Info("delivery service listening", slog.String("addr", cfg.DeliveryAddr))
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("http server error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
