package httpserver

import (
	"encoding/json"
	"net/http"
)

// envelope is the one shape of an API response: data is null on failure and
// error is null on success.
type envelope struct {
	Success bool    `json:"success"`
	Data    any     `json:"data"`
	Error   *string `json:"error"`
}

// WriteData answers with a success envelope holding data, which must be
// encodable as JSON.
func WriteData(w http.ResponseWriter, status int, data any) {
	write(w, status, envelope{Success: true, Data: data})
}

// WriteError answers with a failure envelope. The client sees message, so it
// must not reveal internals.
func WriteError(w http.ResponseWriter, status int, message string) {
	write(w, status, envelope{Error: &message})
}

func write(w http.ResponseWriter, status int, body envelope) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent and a failed write means the client has gone,
	// so there is nobody to tell.
	_ = json.NewEncoder(w).Encode(body)
}
