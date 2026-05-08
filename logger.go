package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"sync"
	"time"
)

const logRingSize = 200

// LogBroadcaster captures slog records, writes them to stderr, and fans them
// out as JSON to any connected SSE subscribers.
type LogBroadcaster struct {
	mu      sync.Mutex
	ring    [logRingSize][]byte
	count   int
	clients map[chan []byte]struct{}
}

func NewLogBroadcaster() *LogBroadcaster {
	return &LogBroadcaster{clients: make(map[chan []byte]struct{})}
}

func (b *LogBroadcaster) publish(entry []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ring[b.count%logRingSize] = entry
	b.count++
	for ch := range b.clients {
		select {
		case ch <- entry:
		default: // drop if subscriber is slow
		}
	}
}

// Subscribe returns a channel of live log entries, a snapshot of recent history,
// and a cancel func that must be called when the subscriber disconnects.
func (b *LogBroadcaster) Subscribe() (<-chan []byte, [][]byte, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()

	n := b.count
	start := 0
	if n > logRingSize {
		start = n % logRingSize
		n = logRingSize
	}
	history := make([][]byte, 0, n)
	for i := 0; i < n; i++ {
		history = append(history, b.ring[(start+i)%logRingSize])
	}

	ch := make(chan []byte, 64)
	b.clients[ch] = struct{}{}

	cancel := func() {
		b.mu.Lock()
		delete(b.clients, ch)
		b.mu.Unlock()
		close(ch)
	}
	return ch, history, cancel
}

// broadcastHandler is a slog.Handler that writes to an underlying handler
// (stderr) and also publishes each record to a LogBroadcaster.
type broadcastHandler struct {
	inner       slog.Handler
	broadcaster *LogBroadcaster
}

func (h *broadcastHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *broadcastHandler) Handle(ctx context.Context, r slog.Record) error {
	if err := h.inner.Handle(ctx, r); err != nil {
		return err
	}

	entry := map[string]any{
		"time":  r.Time.Format(time.RFC3339),
		"level": r.Level.String(),
		"msg":   r.Message,
	}
	r.Attrs(func(a slog.Attr) bool {
		v := a.Value.Any()
		if err, ok := v.(error); ok {
			entry[a.Key] = err.Error()
		} else {
			entry[a.Key] = v
		}
		return true
	})

	if data, err := json.Marshal(entry); err == nil {
		h.broadcaster.publish(data)
	}
	return nil
}

func (h *broadcastHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &broadcastHandler{inner: h.inner.WithAttrs(attrs), broadcaster: h.broadcaster}
}

func (h *broadcastHandler) WithGroup(name string) slog.Handler {
	return &broadcastHandler{inner: h.inner.WithGroup(name), broadcaster: h.broadcaster}
}

// logLevelVar is the live log level; updated at runtime via SetLogLevel.
var logLevelVar = new(slog.LevelVar)

// SetLogLevel updates the active log level at runtime.
func SetLogLevel(level slog.Level) {
	logLevelVar.Set(level)
}

// initLogger sets up slog with the given level and returns a LogBroadcaster
// that SSE clients can subscribe to.
func initLogger(level slog.Level) *LogBroadcaster {
	logLevelVar.Set(level)
	broadcaster := NewLogBroadcaster()
	inner := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevelVar})
	slog.SetDefault(slog.New(&broadcastHandler{inner: inner, broadcaster: broadcaster}))
	return broadcaster
}
