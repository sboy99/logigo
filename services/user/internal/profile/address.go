package profile

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
	"uuid"
)

// The most characters each field of an address may have.
const (
	maxLabelChars      = 50
	maxLineChars       = 200
	maxCityChars       = 100
	maxPostalCodeChars = 20
	countryCodeLetters = 2
)

// AddressFields is what a user says about one of their addresses.
type AddressFields struct {
	Label string
	Line1 string
	// Line2 is optional.
	Line2      string
	City       string
	PostalCode string
	// CountryCode is two letters, kept in upper case.
	CountryCode string
}

// Address is a saved address.
type Address struct {
	ID uuid.UUID
	AddressFields
}

// maxAddresses is how many addresses a user can save.
const maxAddresses = 20

// The ways an address use case can be refused. Their text is shown to the person.
var (
	ErrAddressNotFound = errors.New("address not found")
	ErrAddressLimit    = fmt.Errorf("you can save at most %d addresses", maxAddresses)
)

// InvalidAddressError reports the field that makes an address unacceptable. Its
// text is shown to the person.
type InvalidAddressError struct {
	// Field is the name clients know the field by.
	Field   string
	Problem string
}

func (e *InvalidAddressError) Error() string {
	return e.Field + " " + e.Problem
}

// checked returns the fields trimmed and ready to save, or an
// *InvalidAddressError for the first that is unacceptable.
func (f AddressFields) checked() (AddressFields, error) {
	f.Label = strings.TrimSpace(f.Label)
	f.Line1 = strings.TrimSpace(f.Line1)
	f.Line2 = strings.TrimSpace(f.Line2)
	f.City = strings.TrimSpace(f.City)
	f.PostalCode = strings.TrimSpace(f.PostalCode)
	f.CountryCode = strings.TrimSpace(f.CountryCode)

	texts := []struct {
		field    string
		value    string
		max      int
		required bool
	}{
		{"label", f.Label, maxLabelChars, true},
		{"line1", f.Line1, maxLineChars, true},
		{"line2", f.Line2, maxLineChars, false},
		{"city", f.City, maxCityChars, true},
		{"postal_code", f.PostalCode, maxPostalCodeChars, true},
	}
	for _, text := range texts {
		var problem string
		switch {
		case text.required && text.value == "":
			problem = "must not be empty"
		case utf8.RuneCountInString(text.value) > text.max:
			problem = fmt.Sprintf("must be at most %d characters", text.max)
		// Postgres refuses a null character, and none of them belongs here.
		case strings.ContainsFunc(text.value, unicode.IsControl):
			problem = "must not contain control characters"
		default:
			continue
		}
		return AddressFields{}, &InvalidAddressError{Field: text.field, Problem: problem}
	}
	if !isCountryCode(f.CountryCode) {
		return AddressFields{}, &InvalidAddressError{Field: "country_code", Problem: "must be two letters"}
	}
	f.CountryCode = strings.ToUpper(f.CountryCode)
	return f, nil
}

// isCountryCode reports whether code is two letters from A to Z, in either case.
// It runs before upper-casing, which turns some other letters into these.
func isCountryCode(code string) bool {
	notLetter := func(r rune) bool { return (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') }
	return len(code) == countryCodeLetters && !strings.ContainsFunc(code, notLetter)
}
