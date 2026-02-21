package delivery

import (
	"fmt"
	"strings"
	"sync"

	targetv1 "pubsub-router/proto/target/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// GRPCPool manages a pool of gRPC client connections keyed by endpoint.
// One connection is created per unique endpoint and reused across all callers.
type GRPCPool struct {
	mu    sync.RWMutex
	conns map[string]*grpc.ClientConn
}

// NewGRPCPool creates an empty connection pool.
func NewGRPCPool() *GRPCPool {
	return &GRPCPool{
		conns: make(map[string]*grpc.ClientConn),
	}
}

// Get returns a cached EventReceiverClient for the given endpoint, dialing a new
// connection if one does not already exist. Supports grpc:// (insecure) scheme.
func (p *GRPCPool) Get(endpoint string) (targetv1.EventReceiverClient, error) {
	p.mu.RLock()
	conn, ok := p.conns[endpoint]
	p.mu.RUnlock()
	if ok {
		return targetv1.NewEventReceiverClient(conn), nil
	}

	// Dial a new connection.
	target, err := parseTarget(endpoint)
	if err != nil {
		return nil, fmt.Errorf("parsing grpc endpoint %q: %w", endpoint, err)
	}

	conn, err = grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dialing grpc endpoint %q: %w", endpoint, err)
	}

	p.mu.Lock()
	// Double-check in case another goroutine raced us.
	if existing, ok := p.conns[endpoint]; ok {
		p.mu.Unlock()
		conn.Close()
		return targetv1.NewEventReceiverClient(existing), nil
	}
	p.conns[endpoint] = conn
	p.mu.Unlock()

	return targetv1.NewEventReceiverClient(conn), nil
}

// Close shuts down all connections in the pool.
func (p *GRPCPool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, conn := range p.conns {
		conn.Close()
	}
	p.conns = make(map[string]*grpc.ClientConn)
}

// parseTarget strips the scheme prefix from a gRPC endpoint URL.
// "grpc://host:port" → "host:port"
// "grpcs://host:port" → "host:port" (TLS not yet supported; falls back to insecure)
func parseTarget(endpoint string) (string, error) {
	endpoint = strings.TrimPrefix(endpoint, "grpc://")
	endpoint = strings.TrimPrefix(endpoint, "grpcs://")
	if endpoint == "" {
		return "", fmt.Errorf("empty gRPC target after stripping scheme")
	}
	return endpoint, nil
}
