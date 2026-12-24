package httpserver_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/sboy99/logigo/platform/httpserver"
)

const testShutdownTimeout = time.Second

// startServer runs handler on an ephemeral local port and returns its base URL.
// The server is stopped, and its result checked, when the test ends.
func startServer(t *testing.T, handler http.Handler) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- httpserver.Run(ctx, listener, handler, testShutdownTimeout)
	}()

	t.Cleanup(func() {
		cancel()
		if err := <-result; err != nil {
			t.Errorf("Run returned %v, want nil", err)
		}
	})

	return "http://" + listener.Addr().String()
}

func send(t *testing.T, method, url string) (*http.Response, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, url, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return res, string(body)
}

func TestHealthzAnswersOK(t *testing.T) {
	base := startServer(t, httpserver.NewRouter())

	res, body := send(t, http.MethodGet, base+"/healthz")

	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if want := `{"status":"ok"}`; body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
}

func TestHealthzRejectsOtherMethods(t *testing.T) {
	base := startServer(t, httpserver.NewRouter())

	methods := []string{
		http.MethodHead,
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
	}
	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			res, _ := send(t, method, base+"/healthz")

			if res.StatusCode != http.StatusMethodNotAllowed {
				t.Errorf("status = %d, want 405", res.StatusCode)
			}
		})
	}
}

func TestUnknownPathIsNotFound(t *testing.T) {
	base := startServer(t, httpserver.NewRouter())

	res, _ := send(t, http.MethodGet, base+"/nope")

	if res.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", res.StatusCode)
	}
}

func TestRunReturnsErrorWhenServingFails(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if err := listener.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}

	err = httpserver.Run(t.Context(), listener, httpserver.NewRouter(), testShutdownTimeout)

	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("Run returned %v, want net.ErrClosed", err)
	}
}
