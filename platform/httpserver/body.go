package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// The ways a request body can be unreadable. Their text is fit to show the
// client.
var (
	ErrBodyTooLarge  = errors.New("body is too large")
	ErrMalformedBody = errors.New("body is malformed")
)

// ReadJSON decodes into into a body of at most maxBytes holding one JSON value.
// It returns ErrBodyTooLarge or ErrMalformedBody, never the decoder's own
// message, which may quote a body that holds a secret.
func ReadJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, into any) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return ErrBodyTooLarge
	}
	if err != nil {
		return ErrMalformedBody
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return ErrMalformedBody
	}
	return nil
}
