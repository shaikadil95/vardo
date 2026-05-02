package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// SSEEvent represents a single event broadcast to SSE clients.
type SSEEvent struct {
	Type string          `json:"type"` // "action.recorded", "session.started", "session.ended", "hook.decision"
	Data json.RawMessage `json:"data"`
}

// EventBroker manages SSE client connections and event broadcasting.
type EventBroker struct {
	mu          sync.RWMutex
	subscribers map[string]chan SSEEvent // client ID → event channel
}

// NewEventBroker creates a ready-to-use EventBroker.
func NewEventBroker() *EventBroker {
	return &EventBroker{
		subscribers: make(map[string]chan SSEEvent),
	}
}

// Subscribe registers a new SSE client and returns a read-only event channel.
func (b *EventBroker) Subscribe(clientID string) <-chan SSEEvent {
	b.mu.Lock()
	defer b.mu.Unlock()

	ch := make(chan SSEEvent, 16)
	b.subscribers[clientID] = ch
	return ch
}

// Unsubscribe removes a client and closes its channel.
func (b *EventBroker) Unsubscribe(clientID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if ch, ok := b.subscribers[clientID]; ok {
		delete(b.subscribers, clientID)
		close(ch)
	}
}

// Broadcast sends an event to all connected subscribers.
// Slow clients are skipped (non-blocking send).
func (b *EventBroker) Broadcast(event SSEEvent) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, ch := range b.subscribers {
		select {
		case ch <- event:
		default:
			// Skip slow client to avoid blocking other subscribers.
		}
	}
}

// handleSSE streams server-sent events to the connected client.
func (b *EventBroker) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "SSE_UNSUPPORTED", "streaming not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	clientID := fmt.Sprintf("sse-%s-%d", generateID(), time.Now().UnixNano())
	events := b.Subscribe(clientID)
	defer b.Unsubscribe(clientID)

	log.Printf("[SSE] client %s connected", clientID)
	defer log.Printf("[SSE] client %s disconnected", clientID)

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			// Heartbeat to detect stale connections.
			if _, err := fmt.Fprint(w, ":ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case event, ok := <-events:
			if !ok {
				return
			}
			data, err := json.Marshal(event.Data)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
