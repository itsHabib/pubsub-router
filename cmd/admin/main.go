package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"pubsub-router/internal/admin"
	"pubsub-router/internal/config"
	"pubsub-router/internal/metrics"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg := config.Load()

	// Ensure data directory exists
	dbDir := filepath.Dir(cfg.AdminDBPath)
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		logger.Error("create data directory", "path", dbDir, "error", err)
		os.Exit(1)
	}

	store, err := admin.OpenStore(cfg.AdminDBPath)
	if err != nil {
		logger.Error("open store", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	brokers := admin.ParseBrokers(cfg.KafkaBrokers)
	kafkaAdmin, err := admin.NewKafkaAdmin(brokers)
	if err != nil {
		logger.Error("create kafka admin", "error", err)
		os.Exit(1)
	}
	defer kafkaAdmin.Close()

	registry := metrics.NewRegistry()

	srv := admin.NewServer(store, kafkaAdmin, registry, logger)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	srv.RegisterUI(mux)

	if cfg.PProfEnabled {
		mux.HandleFunc("GET /debug/pprof/", pprof.Index)
		mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
		logger.Info("pprof endpoints enabled")
	}

	httpServer := &http.Server{
		Addr:    cfg.AdminAddr,
		Handler: mux,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Info("starting admin server", "addr", cfg.AdminAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
			cancel()
		}
	}()

	select {
	case sig := <-sigCh:
		logger.Info("received signal, shutting down", "signal", sig)
	case <-ctx.Done():
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "error", err)
	}
	logger.Info("admin server stopped")
}
