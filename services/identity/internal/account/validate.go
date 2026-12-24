package account

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

const (
	// maxEmailBytes is the longest address SMTP can deliver to.
	maxEmailBytes = 254

	minPasswordChars = 8
	maxPasswordChars = 128
)

// The ways input can be unacceptable. Their text is shown to the person, so it
// names the problem.
var (
	ErrInvalidEmail    = errors.New("email is not a valid address")
	ErrInvalidPassword = errors.New("password must be 8 to 128 characters")
)

// checkCredentials returns the normalised email, or what is unacceptable about
// the input.
func checkCredentials(email, password string) (string, error) {
	email = normaliseEmail(email)
	if err := checkEmail(email); err != nil {
		return "", err
	}
	if err := checkPassword(password); err != nil {
		return "", err
	}
	return email, nil
}

// normaliseEmail returns the form an email is checked, stored and looked up in.
func normaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// checkEmail accepts a bare address: no display name, comment or quoting.
func checkEmail(email string) error {
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > maxEmailBytes {
		return ErrInvalidEmail
	}
	return nil
}

func checkPassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < minPasswordChars || length > maxPasswordChars {
		return ErrInvalidPassword
	}
	return nil
}
