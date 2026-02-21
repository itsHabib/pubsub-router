package main

import (
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	targetv1 "pubsub-router/proto/target/v1"
	fakereceiver "pubsub-router/tests/fake-receiver"

	"google.golang.org/grpc"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	grpcAddr := envOrDefault("GRPC_ADDR", ":50051")
	httpAddr := envOrDefault("HTTP_ADDR", ":50052")

	store := fakereceiver.NewEventStore()
	receiver := fakereceiver.NewReceiver(store)

	// Start gRPC server
	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		logger.Error("listen gRPC", "addr", grpcAddr, "error", err)
		os.Exit(1)
	}

	srv := grpc.NewServer()
	targetv1.RegisterEventReceiverServer(srv, receiver)

	go func() {
		logger.Info("fake receiver gRPC server starting", "addr", grpcAddr)
		if err := srv.Serve(lis); err != nil {
			logger.Error("gRPC server error", "error", err)
		}
	}()

	// Start HTTP inspection server
	httpSrv := fakereceiver.NewHTTPServer(receiver)
	mux := http.NewServeMux()
	httpSrv.RegisterRoutes(mux)

	httpServer := &http.Server{
		Addr:    httpAddr,
		Handler: mux,
	}

	go func() {
		logger.Info("fake receiver HTTP server starting", "addr", httpAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("HTTP server error", "error", err)
		}
	}()

	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	logger.Info("received signal, shutting down", "signal", sig)
	srv.GracefulStop()
	httpServer.Close()
	logger.Info("fake receiver stopped")
}

func envOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
