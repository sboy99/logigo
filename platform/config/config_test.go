package config_test

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/sboy99/logigo/platform/config"
)

const variable = "CONFIG_TEST_VALUE"

func TestOptionalParsesAVariableThatIsSet(t *testing.T) {
	t.Setenv(variable, "7")

	got, err := config.Optional(variable, 3, strconv.Atoi)

	if err != nil || got != 7 {
		t.Errorf("Optional = %d, %v, want 7", got, err)
	}
}

func TestOptionalReturnsTheFallbackForAVariableThatIsNotSet(t *testing.T) {
	// Setenv first, so that the variable is restored after the test.
	t.Setenv(variable, "")
	if err := os.Unsetenv(variable); err != nil {
		t.Fatalf("unset: %v", err)
	}

	got, err := config.Optional(variable, 3, strconv.Atoi)

	if err != nil || got != 3 {
		t.Errorf("Optional = %d, %v, want the fallback 3", got, err)
	}
}

func TestOptionalNamesAVariableItCannotParse(t *testing.T) {
	// An empty value is set, so it is parsed rather than replaced.
	for _, value := range []string{"seven", ""} {
		t.Setenv(variable, value)

		got, err := config.Optional(variable, 3, strconv.Atoi)

		if !errors.Is(err, strconv.ErrSyntax) || got != 0 {
			t.Errorf("Optional with %q = %d, %v, want 0 and the parser's error", value, got, err)
			continue
		}
		const want = "invalid " + variable + ": "
		if message := err.Error(); !strings.HasPrefix(message, want) {
			t.Errorf("error = %q, want it to start %q", message, want)
		}
	}
}
