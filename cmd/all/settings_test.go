package main

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestParseDuplicateEveryTakesAWholeNumberOfZeroOrMore(t *testing.T) {
	for text, want := range map[string]int{"0": 0, "1": 1, "25": 25} {
		got, err := parseDuplicateEvery(text)

		if err != nil || got != want {
			t.Errorf("parseDuplicateEvery(%q) = %d, %v, want %d", text, got, err, want)
		}
	}
}

func TestParseDuplicateEveryRefusesAnythingElse(t *testing.T) {
	for _, text := range []string{"", "-1", "1.5", "two", " 2", "99999999999999999999"} {
		if got, err := parseDuplicateEvery(text); err == nil {
			t.Errorf("parseDuplicateEvery(%q) = %d, want an error", text, got)
		}
	}
}

// setRequired sets every setting that has no default, and unsets the optional
// one, whatever the environment the tests run in holds.
func setRequired(t *testing.T) {
	t.Helper()

	t.Setenv(identityDatabaseURLVar, "postgres://localhost/identity")
	t.Setenv(identitySigningKeyVar, base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv(userDatabaseURLVar, "postgres://localhost/users")
	t.Setenv(ordersDatabaseURLVar, "postgres://localhost/orders")
	// Setenv first, so that the variable is restored after the test.
	t.Setenv(duplicateEveryVar, "")
	unset(t, duplicateEveryVar)
}

func unset(t *testing.T, name string) {
	t.Helper()

	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("unset %s: %v", name, err)
	}
}

func TestLoadSettingsReadsUsersDatabaseAndDuplicatesByDefault(t *testing.T) {
	setRequired(t)

	got, err := loadSettings()

	if err != nil {
		t.Fatalf("loadSettings: %v", err)
	}
	if got.userDatabaseURL != "postgres://localhost/users" {
		t.Errorf("userDatabaseURL = %q, want the variable's value", got.userDatabaseURL)
	}
	if got.duplicateEvery != 2 {
		t.Errorf("duplicateEvery = %d, want 2", got.duplicateEvery)
	}
}

func TestLoadSettingsReadsHowOftenToDuplicate(t *testing.T) {
	setRequired(t)
	t.Setenv(duplicateEveryVar, "0")

	got, err := loadSettings()

	if err != nil || got.duplicateEvery != 0 {
		t.Errorf("duplicateEvery = %d, %v, want 0", got.duplicateEvery, err)
	}
}

func TestLoadSettingsNamesAMissingOrInvalidSetting(t *testing.T) {
	tests := map[string]struct {
		spoil func(t *testing.T)
		want  string
	}{
		"no user database": {func(t *testing.T) { unset(t, userDatabaseURLVar) }, "USER_DATABASE_URL is required"},
		"no orders database": {func(t *testing.T) { unset(t, ordersDatabaseURLVar) },
			"ORDERS_DATABASE_URL is required"},
		"a negative number": {func(t *testing.T) { t.Setenv(duplicateEveryVar, "-1") },
			"invalid EVENT_DUPLICATE_EVERY"},
		"an empty number": {func(t *testing.T) { t.Setenv(duplicateEveryVar, "") },
			"invalid EVENT_DUPLICATE_EVERY"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			test.spoil(t)

			_, err := loadSettings()

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("loadSettings returned %v, want %q", err, test.want)
			}
		})
	}
}

func TestLoadSettingsReadsOrdersDatabase(t *testing.T) {
	setRequired(t)

	got, err := loadSettings()

	if err != nil || got.ordersDatabaseURL != "postgres://localhost/orders" {
		t.Errorf("ordersDatabaseURL = %q, %v, want the variable's value", got.ordersDatabaseURL, err)
	}
}
