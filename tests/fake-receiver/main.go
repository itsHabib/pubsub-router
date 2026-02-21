package fakereceiver

import (
	"fmt"
	"log/slog"
	"net"
	"os"

	targetv1 "pubsub-router/proto/target/v1"

	"google.golang.org/grpc"
)

// DefaultGRPCAddr is the default gRPC listen address.
const DefaultGRPCAddr = ":50051"

// StartGRPCServer creates and starts a gRPC server for the fake receiver.
// It blocks until the server is stopped. Call in a goroutine.
func StartGRPCServer(addr string, receiver *Receiver) (*grpc.Server, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen %s: %w", addr, err)
	}

	srv := grpc.NewServer()
	targetv1.RegisterEventReceiverServer(srv, receiver)

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	logger.Info("fake receiver gRPC server starting", "addr", addr)

	go func() {
		if err := srv.Serve(lis); err != nil {
			logger.Error("gRPC server error", "error", err)
		}
	}()

	return srv, nil
}
