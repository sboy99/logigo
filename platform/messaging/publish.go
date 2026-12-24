package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
)

// PublishJSON publishes event on topic as JSON. It is for an event announcing
// something already saved: a failure loses the event and is only logged, with
// subject to say what it was about.
func PublishJSON(ctx context.Context, publisher Publisher, logger *slog.Logger,
	topic, eventID string, event any, subject slog.Attr) {
	payload, err := json.Marshal(event)
	if err != nil {
		err = fmt.Errorf("encode: %w", err)
	} else {
		err = publisher.Publish(ctx, topic, eventID, payload)
	}
	if err != nil {
		logger.ErrorContext(ctx, topic+" not published", subject, "error", err)
	}
}
