package fakereceiver

import (
	"context"
	"net"
	"testing"

	targetv1 "pubsub-router/proto/target/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// startTestServer spins up a gRPC server in-process and returns a client + cleanup func.
func startTestServer(t *testing.T, receiver *Receiver) (targetv1.EventReceiverClient, func()) {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	srv := grpc.NewServer()
	targetv1.RegisterEventReceiverServer(srv, receiver)
	go func() { _ = srv.Serve(lis) }()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		srv.Stop()
		t.Fatalf("dial: %v", err)
	}

	client := targetv1.NewEventReceiverClient(conn)
	cleanup := func() {
		conn.Close()
		srv.Stop()
	}
	return client, cleanup
}

func TestReceiveEvent_RecordsEvent(t *testing.T) {
	store := NewEventStore()
	receiver := NewReceiver(store)
	client, cleanup := startTestServer(t, receiver)
	defer cleanup()

	req := &targetv1.EventRequest{
		Id:             "evt-1",
		Type:           "order.created",
		Source:         "test-service",
		Subject:        "ord-123",
		SubscriptionId: "sub-abc",
		Attempt:        1,
		Payload:        []byte("hello"),
		ContentType:    "application/json",
		Attributes:     map[string]string{"env": "test"},
	}

	resp, err := client.ReceiveEvent(context.Background(), req)
	if err != nil {
		t.Fatalf("ReceiveEvent: %v", err)
	}
	if !resp.Ack {
		t.Fatalf("expected ack=true, got false")
	}

	events := store.All()
	if len(events) != 1 {
		t.Fatalf("expected 1 recorded event, got %d", len(events))
	}

	evt := events[0]
	if evt.ID != "evt-1" {
		t.Errorf("ID: got %q, want %q", evt.ID, "evt-1")
	}
	if evt.Type != "order.created" {
		t.Errorf("Type: got %q, want %q", evt.Type, "order.created")
	}
	if evt.Source != "test-service" {
		t.Errorf("Source: got %q, want %q", evt.Source, "test-service")
	}
	if evt.Subject != "ord-123" {
		t.Errorf("Subject: got %q, want %q", evt.Subject, "ord-123")
	}
	if evt.SubscriptionID != "sub-abc" {
		t.Errorf("SubscriptionID: got %q, want %q", evt.SubscriptionID, "sub-abc")
	}
	if evt.Attempt != 1 {
		t.Errorf("Attempt: got %d, want 1", evt.Attempt)
	}
	if string(evt.Payload) != "hello" {
		t.Errorf("Payload: got %q, want %q", evt.Payload, "hello")
	}
	if evt.ContentType != "application/json" {
		t.Errorf("ContentType: got %q, want %q", evt.ContentType, "application/json")
	}
	if evt.Attributes["env"] != "test" {
		t.Errorf("Attributes[env]: got %q, want %q", evt.Attributes["env"], "test")
	}
	if evt.ReceivedAt.IsZero() {
		t.Error("ReceivedAt should not be zero")
	}
}

func TestReceiveEvent_MultipleEvents(t *testing.T) {
	store := NewEventStore()
	receiver := NewReceiver(store)
	client, cleanup := startTestServer(t, receiver)
	defer cleanup()

	for i := range 5 {
		req := &targetv1.EventRequest{
			Id:             "evt-" + string(rune('0'+i)),
			Type:           "test.event",
			Source:         "test",
			SubscriptionId: "sub-1",
			Attempt:        int32(i + 1),
		}
		_, err := client.ReceiveEvent(context.Background(), req)
		if err != nil {
			t.Fatalf("ReceiveEvent[%d]: %v", i, err)
		}
	}

	if got := store.Count(); got != 5 {
		t.Fatalf("Count: got %d, want 5", got)
	}
}

func TestEventStore_BySubscriptionID(t *testing.T) {
	store := NewEventStore()
	store.Record(ReceivedEvent{ID: "1", SubscriptionID: "sub-a"})
	store.Record(ReceivedEvent{ID: "2", SubscriptionID: "sub-b"})
	store.Record(ReceivedEvent{ID: "3", SubscriptionID: "sub-a"})

	got := store.BySubscriptionID("sub-a")
	if len(got) != 2 {
		t.Fatalf("expected 2 events for sub-a, got %d", len(got))
	}
	if got[0].ID != "1" || got[1].ID != "3" {
		t.Errorf("unexpected event IDs: %v, %v", got[0].ID, got[1].ID)
	}
}

func TestEventStore_Reset(t *testing.T) {
	store := NewEventStore()
	store.Record(ReceivedEvent{ID: "1"})
	store.Record(ReceivedEvent{ID: "2"})

	if store.Count() != 2 {
		t.Fatalf("expected 2 before reset")
	}

	store.Reset()

	if store.Count() != 0 {
		t.Fatalf("expected 0 after reset, got %d", store.Count())
	}

	all := store.All()
	if len(all) != 0 {
		t.Fatalf("expected empty slice after reset, got %d", len(all))
	}
}

func TestReceiveEvent_AlwaysFail(t *testing.T) {
	store := NewEventStore()
	receiver := NewReceiver(store)
	receiver.SetConfig(FailureConfig{Mode: ModeAlwaysFail, FailCode: "UNAVAILABLE"})
	client, cleanup := startTestServer(t, receiver)
	defer cleanup()

	req := &targetv1.EventRequest{Id: "evt-1", Type: "test", Source: "test"}
	_, err := client.ReceiveEvent(context.Background(), req)
	if err == nil {
		t.Fatal("expected error in always_fail mode")
	}

	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.Unavailable {
		t.Errorf("expected UNAVAILABLE, got %v", st.Code())
	}

	// Event should still be recorded
	if store.Count() != 1 {
		t.Errorf("expected 1 recorded event, got %d", store.Count())
	}
}

func TestReceiveEvent_AlwaysFail_InternalCode(t *testing.T) {
	store := NewEventStore()
	receiver := NewReceiver(store)
	receiver.SetConfig(FailureConfig{Mode: ModeAlwaysFail, FailCode: "INTERNAL"})
	client, cleanup := startTestServer(t, receiver)
	defer cleanup()

	req := &targetv1.EventRequest{Id: "evt-1", Type: "test", Source: "test"}
	_, err := client.ReceiveEvent(context.Background(), req)
	if err == nil {
		t.Fatal("expected error")
	}

	st, _ := status.FromError(err)
	if st.Code() != codes.Internal {
		t.Errorf("expected INTERNAL, got %v", st.Code())
	}
}

func TestReceiveEvent_FailFirstN(t *testing.T) {
	store := NewEventStore()
	receiver := NewReceiver(store)
	receiver.SetConfig(FailureConfig{Mode: ModeFailFirstN, FailCount: 2, FailCode: "UNAVAILABLE"})
	client, cleanup := startTestServer(t, receiver)
	defer cleanup()

	req := &targetv1.EventRequest{Id: "evt-1", Type: "test", Source: "test"}

	// First 2 requests should fail
	for i := range 2 {
		_, err := client.ReceiveEvent(context.Background(), req)
		if err == nil {
			t.Fatalf("request %d: expected error in fail_first_n mode", i+1)
		}
		st, _ := status.FromError(err)
		if st.Code() != codes.Unavailable {
			t.Errorf("request %d: expected UNAVAILABLE, got %v", i+1, st.Code())
		}
	}

	// Third request should succeed
	resp, err := client.ReceiveEvent(context.Background(), req)
	if err != nil {
		t.Fatalf("request 3: expected success, got %v", err)
	}
	if !resp.Ack {
		t.Error("request 3: expected ack=true")
	}

	// All 3 events should be recorded
	if store.Count() != 3 {
		t.Errorf("expected 3 recorded events, got %d", store.Count())
	}
}

func TestReceiveEvent_FailFirstN_ResetCounter(t *testing.T) {
	store := NewEventStore()
	receiver := NewReceiver(store)
	receiver.SetConfig(FailureConfig{Mode: ModeFailFirstN, FailCount: 1, FailCode: "UNAVAILABLE"})
	client, cleanup := startTestServer(t, receiver)
	defer cleanup()

	req := &targetv1.EventRequest{Id: "evt-1", Type: "test", Source: "test"}

	// First request fails
	_, err := client.ReceiveEvent(context.Background(), req)
	if err == nil {
		t.Fatal("expected error")
	}

	// Reset state (should reset request counter)
	receiver.ResetState()

	// First request after reset should fail again
	_, err = client.ReceiveEvent(context.Background(), req)
	if err == nil {
		t.Fatal("expected error after reset")
	}
}

func TestReceiveEvent_Delay(t *testing.T) {
	store := NewEventStore()
	receiver := NewReceiver(store)
	receiver.SetConfig(FailureConfig{Mode: ModeDelay, DelayMs: 50})
	client, cleanup := startTestServer(t, receiver)
	defer cleanup()

	req := &targetv1.EventRequest{Id: "evt-1", Type: "test", Source: "test"}

	resp, err := client.ReceiveEvent(context.Background(), req)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if !resp.Ack {
		t.Error("expected ack=true")
	}

	if store.Count() != 1 {
		t.Errorf("expected 1 recorded event, got %d", store.Count())
	}
}

func TestReceiveEvent_ConfigChangeImmediate(t *testing.T) {
	store := NewEventStore()
	receiver := NewReceiver(store)
	client, cleanup := startTestServer(t, receiver)
	defer cleanup()

	req := &targetv1.EventRequest{Id: "evt-1", Type: "test", Source: "test"}

	// Default mode: success
	resp, err := client.ReceiveEvent(context.Background(), req)
	if err != nil {
		t.Fatalf("expected success in default mode, got %v", err)
	}
	if !resp.Ack {
		t.Error("expected ack=true")
	}

	// Switch to always_fail
	receiver.SetConfig(FailureConfig{Mode: ModeAlwaysFail, FailCode: "UNAVAILABLE"})

	_, err = client.ReceiveEvent(context.Background(), req)
	if err == nil {
		t.Fatal("expected error after switching to always_fail")
	}

	// Switch back to success
	receiver.SetConfig(FailureConfig{Mode: ModeSuccess})

	resp, err = client.ReceiveEvent(context.Background(), req)
	if err != nil {
		t.Fatalf("expected success after switching back, got %v", err)
	}
	if !resp.Ack {
		t.Error("expected ack=true after switching back")
	}

	// All 3 attempts recorded
	if store.Count() != 3 {
		t.Errorf("expected 3 recorded events, got %d", store.Count())
	}
}
