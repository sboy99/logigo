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

// FieldTypeError is an ErrMalformedBody whose cause is one field holding the
// wrong type of value.
type FieldTypeError struct {
	// Field is taken from into's JSON tags, so it quotes nothing from the body.
	// That holds for a struct of plain fields, not for one holding a map.
	Field string
}

func (e *FieldTypeError) Error() string { return ErrMalformedBody.Error() }

func (e *FieldTypeError) Unwrap() error { return ErrMalformedBody }

// ReadJSON decodes into into a body of at most maxBytes holding one JSON value.
// It returns ErrBodyTooLarge, ErrMalformedBody or a *FieldTypeError, never the decoder's own
// message, which may quote a body that holds a secret.
func ReadJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, into any) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return ErrBodyTooLarge
	}
	if err != nil {
		return ErrMalformedBody
	}
	err = json.Unmarshal(raw, into)
	// A body that is not an object at all names no field.
	if wrong, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && wrong.Field != "" {
		return &FieldTypeError{Field: wrong.Field}
	}
	if err != nil {
		return ErrMalformedBody
	}
	return nil
}
