package httpserver_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sboy99/logigo/platform/httpserver"
)

var errTaken = errors.New("that is taken")

// refuseWith returns the answer to a request that failed with err, and the log.
func refuseWith(err error) (*httptest.ResponseRecorder, string) {
	var logs bytes.Buffer
	writer := httpserver.NewErrorWriter(slog.New(slog.NewJSONHandler(&logs, nil)),
		httpserver.KnownError{Err: errTaken, Status: http.StatusConflict})
	recorder := httptest.NewRecorder()
	writer.Refuse(recorder, httptest.NewRequest(http.MethodGet, "/", nil), "take failed", err)
	return recorder, logs.String()
}

func TestRefuseTellsTheClientAKnownErrorWithoutWhatWrapsIt(t *testing.T) {
	got, logs := refuseWith(fmt.Errorf("row 7 of secrets: %w", errTaken))

	const want = `{"success":false,"data":null,"error":"that is taken"}` + "\n"
	if got.Code != http.StatusConflict || got.Body.String() != want {
		t.Errorf("response = %d %s, want 409 %s", got.Code, got.Body, want)
	}
	if logs != "" {
		t.Errorf("log = %s, want nothing", logs)
	}
}

func TestRefuseHidesAndLogsAnyOtherError(t *testing.T) {
	got, logs := refuseWith(errors.New("disk is on fire"))

	const want = `{"success":false,"data":null,"error":"something went wrong"}` + "\n"
	if got.Code != http.StatusInternalServerError || got.Body.String() != want {
		t.Errorf("response = %d %s, want 500 %s", got.Code, got.Body, want)
	}
	for _, part := range []string{`"level":"ERROR"`, `"msg":"take failed"`, `"error":"disk is on fire"`} {
		if !strings.Contains(logs, part) {
			t.Errorf("log = %s, want %s", logs, part)
		}
	}
}
