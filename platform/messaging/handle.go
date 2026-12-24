package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// handleTimeout bounds the work for one event. A bus's context may never be
// cancelled, so without it a stuck database would hold goroutines for ever.
const handleTimeout = 5 * time.Second

// Versioned returns a Handler that decodes a JSON payload of the version into an
// E and hands it to handle, which has a limited time. A payload that is
// unreadable or of another version is refused.
func Versioned[E any](version int, handle func(ctx context.Context, event E) error) Handler {
	return func(ctx context.Context, payload []byte) error {
		event, err := decode[E](payload, version)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, handleTimeout)
		defer cancel()
		return handle(ctx, event)
	}
}

func decode[E any](payload []byte, version int) (E, error) {
	var none, event E
	// The version comes first: another one may give the fields other shapes.
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(payload, &header); err != nil {
		return none, fmt.Errorf("unreadable payload: %w", err)
	}
	if header.Version != version {
		return none, fmt.Errorf("unsupported version %d", header.Version)
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		return none, fmt.Errorf("unreadable payload: %w", err)
	}
	return event, nil
}
