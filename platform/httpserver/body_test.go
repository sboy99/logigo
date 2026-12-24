package httpserver_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/sboy99/logigo/platform/httpserver"
)

// bodyLimit is what the tests allow a body to hold.
const bodyLimit = 32

type note struct {
	Text string `json:"text"`
}

func readNote(r *http.Request) (note, error) {
	var got note
	err := httpserver.ReadJSON(httptest.NewRecorder(), r, bodyLimit, &got)
	return got, err
}

func posting(body string) *http.Request {
	return httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
}

func TestReadJSONDecodesABodyUpToTheLimit(t *testing.T) {
	// 11 bytes of JSON around 21 of text is exactly the limit.
	text := strings.Repeat("a", 21)

	got, err := readNote(posting(`{"text":"` + text + `"}`))

	if err != nil || got.Text != text {
		t.Errorf("ReadJSON = %+v, %v, want the text", got, err)
	}
}

func TestReadJSONRefusesABodyOverTheLimit(t *testing.T) {
	_, err := readNote(posting(`{"text":"` + strings.Repeat("a", 22) + `"}`))

	if !errors.Is(err, httpserver.ErrBodyTooLarge) {
		t.Errorf("ReadJSON returned %v, want ErrBodyTooLarge", err)
	}
}

func TestReadJSONRefusesAMalformedBody(t *testing.T) {
	bodies := map[string]string{
		"empty":          "",
		"not JSON":       "text=hello",
		"truncated":      `{"text":"hello"`,
		"a second value": `{}{}`,
		"not an object":  `["hello"]`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			_, err := readNote(posting(body))

			// The error is compared whole: it must not quote the body.
			if err != httpserver.ErrMalformedBody {
				t.Errorf("ReadJSON returned %v, want ErrMalformedBody", err)
			}
		})
	}
}

func TestReadJSONNamesAFieldOfTheWrongType(t *testing.T) {
	_, err := readNote(posting(`{"text":12345}`))

	wrong, ok := errors.AsType[*httpserver.FieldTypeError](err)
	if !ok || wrong.Field != "text" {
		t.Fatalf("ReadJSON returned %#v, want a FieldTypeError for text", err)
	}
	if !errors.Is(err, httpserver.ErrMalformedBody) {
		t.Errorf("ReadJSON returned %v, want it to be ErrMalformedBody too", err)
	}
	// The whole text, so that it cannot quote the body.
	if err.Error() != "body is malformed" {
		t.Errorf("error = %q, want %q", err, "body is malformed")
	}
}

func TestReadJSONRefusesABodyThatCannotBeRead(t *testing.T) {
	broken := httptest.NewRequest(http.MethodPost, "/", iotest.ErrReader(errors.New("connection lost")))

	_, err := readNote(broken)

	if err != httpserver.ErrMalformedBody {
		t.Errorf("ReadJSON returned %v, want ErrMalformedBody", err)
	}
}
