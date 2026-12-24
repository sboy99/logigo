// Package membus is an event bus that lives in the program's memory.
package membus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"sync"

	"github.com/sboy99/logigo/platform/messaging"
)

// ErrClosed reports an event published after the bus finished closing.
var ErrClosed = errors.New("event bus is closed")

// Bus delivers events to the subscribers in this process.
type Bus struct {
	logger *slog.Logger

	mu       sync.Mutex
	handlers map[string][]messaging.Handler
	pending  map[*delivery]struct{} // deliveries that have not finished
	closing  bool
	drained  chan struct{} // closed once closing and nothing is pending
}

// delivery is one event on its way to one subscriber.
type delivery struct {
	topic   string
	eventID string
}

var (
	_ messaging.Publisher  = (*Bus)(nil)
	_ messaging.Subscriber = (*Bus)(nil)
)

// New returns a Bus that reports failed deliveries to logger.
func New(logger *slog.Logger) *Bus {
	return &Bus{
		logger:   logger,
		handlers: map[string][]messaging.Handler{},
		pending:  map[*delivery]struct{}{},
		drained:  make(chan struct{}),
	}
}

// Subscribe calls handler for every event published to topic from now on.
func (b *Bus) Subscribe(topic string, handler messaging.Handler) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[topic] = append(b.handlers[topic], handler)
	return nil
}

// Publish starts a delivery of payload to each of the topic's subscribers, each
// on a goroutine of its own, and returns without waiting for them. The handlers
// get ctx's values but not its cancellation.
func (b *Bus) Publish(ctx context.Context, topic, eventID string, payload []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	// While deliveries are pending a handler may still publish what follows from
	// its event.
	if b.closing && len(b.pending) == 0 {
		return ErrClosed
	}
	for _, handler := range b.handlers[topic] {
		started := &delivery{topic: topic, eventID: eventID}
		b.pending[started] = struct{}{}
		go b.deliver(context.WithoutCancel(ctx), started, handler, slices.Clone(payload))
	}
	return nil
}

// Close waits for the pending deliveries to finish, after which Publish returns
// ErrClosed. It gives up when ctx is done, logging each delivery it abandons and
// leaving it running.
func (b *Bus) Close(ctx context.Context) error {
	b.mu.Lock()
	if !b.closing {
		b.closing = true
		if len(b.pending) == 0 {
			close(b.drained)
		}
	}
	b.mu.Unlock()

	select {
	case <-b.drained:
		return nil
	case <-ctx.Done():
	}
	if b.logAbandoned(ctx) == 0 {
		return nil // the last delivery finished as ctx ran out
	}
	return fmt.Errorf("wait for event deliveries: %w", ctx.Err())
}

// logAbandoned logs the deliveries still pending and returns how many there are.
func (b *Bus) logAbandoned(ctx context.Context) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	for abandoned := range b.pending {
		b.logger.ErrorContext(ctx, "event delivery abandoned",
			"topic", abandoned.topic, "event_id", abandoned.eventID)
	}
	return len(b.pending)
}

// deliver runs one handler. Whatever goes wrong in it is logged and goes no
// further.
func (b *Bus) deliver(ctx context.Context, d *delivery, handler messaging.Handler, payload []byte) {
	defer b.finish(d)
	defer func() {
		if recovered := recover(); recovered != nil {
			b.logger.ErrorContext(ctx, "event handler panicked",
				"topic", d.topic, "event_id", d.eventID, "panic", recovered, "stack", string(debug.Stack()))
		}
	}()
	if err := handler(ctx, payload); err != nil {
		b.logger.ErrorContext(ctx, "event handler failed", "topic", d.topic, "event_id", d.eventID, "error", err)
	}
}

func (b *Bus) finish(finished *delivery) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, finished)
	if b.closing && len(b.pending) == 0 {
		close(b.drained)
	}
}
