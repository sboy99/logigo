package profile

import (
	"errors"
	"strings"
	"testing"
)

var acceptable = AddressFields{
	Label: "Home", Line1: "12 Park Street", Line2: "Flat 3",
	City: "Kolkata", PostalCode: "700016", CountryCode: "IN",
}

func TestCheckedTrimsEveryFieldAndUpperCasesTheCountryCode(t *testing.T) {
	given := AddressFields{
		Label: " Home ", Line1: "\t12 Park Street\n", Line2: "  ",
		City: " Kolkata ", PostalCode: " 700016 ", CountryCode: " iN ",
	}

	got, err := given.checked()

	want := AddressFields{Label: "Home", Line1: "12 Park Street",
		City: "Kolkata", PostalCode: "700016", CountryCode: "IN"}
	if err != nil || got != want {
		t.Errorf("checked = %+v, %v, want %+v", got, err, want)
	}
}

func TestCheckedRefusesNamingTheField(t *testing.T) {
	tests := map[string]struct {
		change func(*AddressFields)
		want   string
	}{
		"blank label":   {func(f *AddressFields) { f.Label = " " }, "label must not be empty"},
		"no first line": {func(f *AddressFields) { f.Line1 = "" }, "line1 must not be empty"},
		"long second line": {func(f *AddressFields) { f.Line2 = strings.Repeat("a", 201) },
			"line2 must be at most 200 characters"},
		"control character": {func(f *AddressFields) { f.City = "Kol\x00kata" },
			"city must not contain control characters"},
		"no postal code":   {func(f *AddressFields) { f.PostalCode = "" }, "postal_code must not be empty"},
		"one letter":       {func(f *AddressFields) { f.CountryCode = "I" }, "country_code must be two letters"},
		"a long s":         {func(f *AddressFields) { f.CountryCode = "ſa" }, "country_code must be two letters"},
		"a dotless i":      {func(f *AddressFields) { f.CountryCode = "ın" }, "country_code must be two letters"},
		"two byte letter":  {func(f *AddressFields) { f.CountryCode = "é" }, "country_code must be two letters"},
		"first of several": {func(f *AddressFields) { f.City, f.CountryCode = "", "" }, "city must not be empty"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			given := acceptable
			test.change(&given)

			got, err := given.checked()

			invalid, ok := errors.AsType[*InvalidAddressError](err)
			if !ok || invalid.Error() != test.want {
				t.Errorf("checked returned %v, want %q", err, test.want)
			}
			if got != (AddressFields{}) {
				t.Errorf("checked = %+v, want no fields", got)
			}
		})
	}
}
