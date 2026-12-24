package httpserver

import (
	"errors"
	"log/slog"
	"net/http"
)

// KnownError is an error a client is told about, with the status that goes with
// it. Its text is shown to them.
type KnownError struct {
	Err    error
	Status int
}

// ErrorWriter answers requests that failed.
type ErrorWriter struct {
	logger *slog.Logger
	known  []KnownError
}

// NewErrorWriter returns an ErrorWriter that tells clients about the known errors
// and logs every other one to logger.
func NewErrorWriter(logger *slog.Logger, known ...KnownError) *ErrorWriter {
	return &ErrorWriter{logger: logger, known: known}
}

// Refuse answers for work that failed. Any error that is not one of the known
// ones is unexpected, and logged under message.
func (e *ErrorWriter) Refuse(w http.ResponseWriter, r *http.Request, message string, err error) {
	for _, known := range e.known {
		if errors.Is(err, known.Err) {
			// The known error's own text: what wraps it is not for the client.
			WriteError(w, known.Status, known.Err.Error())
			return
		}
	}
	e.Fail(w, r, message, err)
}

// Fail logs what went wrong and tells the client only that something did.
func (e *ErrorWriter) Fail(w http.ResponseWriter, r *http.Request, message string, err error) {
	e.logger.ErrorContext(r.Context(), message, "error", err)
	WriteInternalError(w)
}
