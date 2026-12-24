package order

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The most characters each field of an address may have.
const (
	maxLineChars       = 200
	maxCityChars       = 100
	maxPostalCodeChars = 20
	countryCodeLetters = 2
)

// Address is a place a package is collected from or taken to.
type Address struct {
	Line1 string
	// Line2 is optional.
	Line2      string
	City       string
	PostalCode string
	// CountryCode is two letters, kept in upper case.
	CountryCode string
}

// InvalidAddressError reports the field that makes a drop-off address
// unacceptable. Its text is shown to the person.
type InvalidAddressError struct {
	// Field is the name clients know the field by.
	Field   string
	Problem string
}

func (e *InvalidAddressError) Error() string {
	return e.Field + " " + e.Problem
}

// checked returns the drop-off address trimmed and ready to save, or an
// *InvalidAddressError for the first field that is unacceptable.
func (a Address) checked() (Address, error) {
	a.Line1 = strings.TrimSpace(a.Line1)
	a.Line2 = strings.TrimSpace(a.Line2)
	a.City = strings.TrimSpace(a.City)
	a.PostalCode = strings.TrimSpace(a.PostalCode)
	a.CountryCode = strings.TrimSpace(a.CountryCode)

	texts := []struct {
		field    string
		value    string
		max      int
		required bool
	}{
		{"dropoff.line1", a.Line1, maxLineChars, true},
		{"dropoff.line2", a.Line2, maxLineChars, false},
		{"dropoff.city", a.City, maxCityChars, true},
		{"dropoff.postal_code", a.PostalCode, maxPostalCodeChars, true},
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
		return Address{}, &InvalidAddressError{Field: text.field, Problem: problem}
	}
	if !isCountryCode(a.CountryCode) {
		return Address{}, &InvalidAddressError{Field: "dropoff.country_code", Problem: "must be two letters"}
	}
	a.CountryCode = strings.ToUpper(a.CountryCode)
	return a, nil
}

// isCountryCode reports whether code is two letters from A to Z, in either case.
// It runs before upper-casing, which turns some other letters into these.
func isCountryCode(code string) bool {
	notLetter := func(r rune) bool { return (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') }
	return len(code) == countryCodeLetters && !strings.ContainsFunc(code, notLetter)
}
