package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEventBroker_SubscribeUnsubscribe(t *testing.T) {
	broker := NewEventBroker()

	ch := broker.Subscribe("client-1")
	if ch == nil {
		t.Fatal("Subscribe returned nil channel")
	}

	broker.mu.RLock()
	if _, ok := broker.subscribers["client-1"]; !ok {
		t.Error("client-1 not found in subscribers after Subscribe")
	}
	broker.mu.RUnlock()

	broker.Unsubscribe("client-1")

	broker.mu.RLock()
	if _, ok := broker.subscribers["client-1"]; ok {
		t.Error("client-1 still in subscribers after Unsubscribe")
	}
	broker.mu.RUnlock()

	// Channel should be closed after unsubscribe.
	_, open := <-ch
	if open {
		t.Error("channel still open after Unsubscribe")
	}

	// Unsubscribing a non-existent client should not panic.
	broker.Unsubscribe("nonexistent")
}

func TestEventBroker_Broadcast(t *testing.T) {
	broker := NewEventBroker()

	ch1 := broker.Subscribe("client-1")
	ch2 := broker.Subscribe("client-2")

	event := SSEEvent{
		Type: "action.recorded",
		Data: json.RawMessage(`{"id":"act-1"}`),
	}
	broker.Broadcast(event)

	select {
	case got := <-ch1:
		if got.Type != event.Type {
			t.Errorf("client-1: type = %q, want %q", got.Type, event.Type)
		}
		if string(got.Data) != string(event.Data) {
			t.Errorf("client-1: data = %s, want %s", got.Data, event.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("client-1: timed out waiting for event")
	}

	select {
	case got := <-ch2:
		if got.Type != event.Type {
			t.Errorf("client-2: type = %q, want %q", got.Type, event.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("client-2: timed out waiting for event")
	}

	broker.Unsubscribe("client-1")
	broker.Unsubscribe("client-2")
}

func TestEventBroker_BroadcastNonBlocking(t *testing.T) {
	broker := NewEventBroker()

	// Subscribe a slow client — never read from its channel.
	_ = broker.Subscribe("slow-client")
	fastCh := broker.Subscribe("fast-client")

	// Fill up the slow client's buffer.
	for i := 0; i < 20; i++ {
		broker.Broadcast(SSEEvent{
			Type: "action.recorded",
			Data: json.RawMessage(`{"i":1}`),
		})
	}

	// The fast client should still receive the most recent events
	// that fit in its buffer; the important thing is that Broadcast
	// did not block.
	received := 0
	for {
		select {
		case <-fastCh:
			received++
		default:
			goto done
		}
	}
done:
	if received == 0 {
		t.Error("fast client received no events; Broadcast may have blocked on slow client")
	}

	broker.Unsubscribe("slow-client")
	broker.Unsubscribe("fast-client")
}

func TestSSEHandler(t *testing.T) {
	srv := newTestServer(&mockHandler{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
	req = req.WithContext(ctx)
	rr := httptest.NewRecorder()

	// Run the handler in a goroutine because it blocks until the
	// request context is cancelled.
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.httpServer.Handler.ServeHTTP(rr, req)
	}()

	// Give the handler a moment to set headers and start streaming.
	time.Sleep(50 * time.Millisecond)

	// Broadcast an event while the client is connected.
	srv.EventBroker.Broadcast(SSEEvent{
		Type: "session.started",
		Data: json.RawMessage(`{"session_id":"s1"}`),
	})

	// Allow time for the event to be written.
	time.Sleep(50 * time.Millisecond)

	// Cancel context to stop the handler, then wait for it to finish
	// so we can safely read the response.
	cancel()
	<-done

	body := rr.Body.String()

	// Verify SSE headers.
	if ct := rr.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}
	if cc := rr.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	if conn := rr.Header().Get("Connection"); conn != "keep-alive" {
		t.Errorf("Connection = %q, want keep-alive", conn)
	}

	// Verify the SSE event format in the body.
	scanner := bufio.NewScanner(strings.NewReader(body))
	var foundEvent, foundData bool
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: session.started") {
			foundEvent = true
		}
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, `"session_id"`) {
			foundData = true
		}
	}
	if !foundEvent {
		t.Errorf("SSE stream missing 'event: session.started' line; body:\n%s", body)
	}
	if !foundData {
		t.Errorf("SSE stream missing data line with session_id; body:\n%s", body)
	}
}
