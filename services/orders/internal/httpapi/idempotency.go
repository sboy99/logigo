package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const (
	idempotencyKeyHeader = "Idempotency-Key"
	// maxIdempotencyKeyChars is far more than a UUID needs.
	maxIdempotencyKeyChars = 255
)

// readIdempotencyKey returns the key a booking was sent with. The text of its
// error is fit to show the client.
func readIdempotencyKey(r *http.Request) (string, error) {
	key := strings.TrimSpace(r.Header.Get(idempotencyKeyHeader))
	switch {
	case key == "":
		return "", errors.New(idempotencyKeyHeader + " header is required")
	case len(key) > maxIdempotencyKeyChars:
		return "", fmt.Errorf("%s must be at most %d characters", idempotencyKeyHeader, maxIdempotencyKeyChars)
	// A header may hold bytes that are not text, which Postgres refuses.
	case strings.ContainsFunc(key, func(c rune) bool { return c < ' ' || c > '~' }):
		return "", errors.New(idempotencyKeyHeader + " must be printable ASCII")
	}
	return key, nil
}
