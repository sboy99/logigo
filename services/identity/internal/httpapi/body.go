package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// maxBodyBytes leaves room for the longest email and password, however their
// characters are escaped.
const maxBodyBytes = 4 * 1024

// The ways a body can be unreadable. Their text is shown to the client.
var (
	errBodyTooLarge  = errors.New("body is too large")
	errMalformedBody = errors.New("body must be a JSON object with an email and a password")
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// readCredentials reads a body holding exactly one JSON object.
func readCredentials(w http.ResponseWriter, r *http.Request) (credentials, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return credentials{}, errBodyTooLarge
	}
	if err != nil {
		return credentials{}, errMalformedBody
	}
	var body credentials
	if err := json.Unmarshal(raw, &body); err != nil {
		// The decoder's message may quote the body, which holds a password.
		return credentials{}, errMalformedBody
	}
	return body, nil
}
