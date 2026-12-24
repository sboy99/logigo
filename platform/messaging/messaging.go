// Package messaging is how services send events to one another, whichever bus
// carries them.
package messaging

import "context"

// Handler processes the payload of one event.
type Handler func(ctx context.Context, payload []byte) error

// Publisher sends events.
type Publisher interface {
	// Publish hands payload to the bus. It does not wait for subscribers, so an
	// error means only that the bus did not take the event.
	Publish(ctx context.Context, topic string, payload []byte) error
}

// Subscriber receives events.
type Subscriber interface {
	// Subscribe calls handler for every event published to topic from now on.
	Subscribe(topic string, handler Handler) error
}
