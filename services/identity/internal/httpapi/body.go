package httpapi

import (
	"errors"
	"net/http"

	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/identity/internal/account"
)

// maxBodyBytes leaves room for the longest email and password, however their
// characters are escaped.
const maxBodyBytes = 4 * 1024

// errNotCredentials tells the client what a readable body holds. Its text is
// shown to them.
var errNotCredentials = errors.New("body must be a JSON object with an email and a password")

type credentialsBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// readCredentials reads a body holding exactly one JSON object. The text of its
// error is fit to show the client.
func readCredentials(w http.ResponseWriter, r *http.Request) (account.Credentials, error) {
	var body credentialsBody
	err := httpserver.ReadJSON(w, r, maxBodyBytes, &body)
	if errors.Is(err, httpserver.ErrMalformedBody) {
		return account.Credentials{}, errNotCredentials
	}
	if err != nil {
		return account.Credentials{}, err
	}
	return account.Credentials{Email: body.Email, Password: body.Password}, nil
}
