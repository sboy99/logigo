package httpserver_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/sboy99/logigo/platform/httpserver"
)

const testShutdownTimeout = time.Second

var discard = slog.New(slog.DiscardHandler)

// startServer runs handler on an ephemeral local port and returns its base URL.
// The server is stopped, and its result checked, when the test ends.
func startServer(t *testing.T, handler http.Handler) string {
	t.Helper()

	listener := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	result := run(ctx, listener, handler, testShutdownTimeout)

	t.Cleanup(func() {
		cancel()
		if err := <-result; err != nil {
			t.Errorf("Run returned %v, want nil", err)
		}
	})

	return "http://" + listener.Addr().String()
}

func listen(t *testing.T) net.Listener {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	return listener
}

// run starts httpserver.Run and returns the channel that receives its result.
func run(ctx context.Context, listener net.Listener, handler http.Handler, timeout time.Duration) <-chan error {
	result := make(chan error, 1)
	go func() { result <- httpserver.Run(ctx, listener, handler, timeout) }()
	return result
}

// watchedListener closes closed once the server stops listening, which is how a
// test learns that shutdown has started.
type watchedListener struct {
	net.Listener
	closed chan struct{}
	once   sync.Once
}

func watch(listener net.Listener) *watchedListener {
	return &watchedListener{Listener: listener, closed: make(chan struct{})}
}

func (l *watchedListener) Close() error {
	err := l.Listener.Close()
	l.once.Do(func() { close(l.closed) })
	return err
}

type reply struct {
	status int
	body   string
	err    error
}

// slowServer is a running server with one request held open on a test route.
type slowServer struct {
	address  string
	shutdown context.CancelFunc
	stopping <-chan struct{} // closed once the server stops listening
	release  func()          // lets the held request answer
	reply    <-chan reply    // what the client of the held request got
	result   <-chan error    // what Run returned
}

// startSlowRequest runs the shared router plus a slow route, and returns once a
// request to that route is inside its handler.
func startSlowRequest(t *testing.T, timeout time.Duration) slowServer {
	t.Helper()

	entered := make(chan struct{})
	released := make(chan struct{})
	release := sync.OnceFunc(func() { close(released) })
	router := httpserver.NewRouter(discard)
	router.Get("/slow", func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-released
		_, _ = io.WriteString(w, "done")
	})

	listener := watch(listen(t))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		release()
		cancel()
	})
	result := run(ctx, listener, router, timeout)

	address := listener.Addr().String()
	replies := make(chan reply, 1)
	go func() { replies <- get("http://" + address + "/slow") }()
	select {
	case <-entered:
	case got := <-replies:
		t.Fatalf("request ended before reaching the handler: %+v", got)
	}

	return slowServer{
		address:  address,
		shutdown: cancel,
		stopping: listener.closed,
		release:  release,
		reply:    replies,
		result:   result,
	}
}

func get(url string) reply {
	res, err := http.Get(url)
	if err != nil {
		return reply{err: err}
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	return reply{status: res.StatusCode, body: string(body), err: err}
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
	base := startServer(t, httpserver.NewRouter(discard))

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
	base := startServer(t, httpserver.NewRouter(discard))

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
	base := startServer(t, httpserver.NewRouter(discard))

	res, _ := send(t, http.MethodGet, base+"/nope")

	if res.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", res.StatusCode)
	}
}

func TestRunReturnsErrorWhenServingFails(t *testing.T) {
	listener := listen(t)
	if err := listener.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}

	err := httpserver.Run(t.Context(), listener, httpserver.NewRouter(discard), testShutdownTimeout)

	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("Run returned %v, want net.ErrClosed", err)
	}
}

func TestShutdownCompletesInFlightRequest(t *testing.T) {
	server := startSlowRequest(t, testShutdownTimeout)

	server.shutdown()
	<-server.stopping
	server.release()

	got := <-server.reply
	if got.err != nil || got.status != http.StatusOK || got.body != "done" {
		t.Errorf("reply = %+v, want 200 done", got)
	}
	if err := <-server.result; err != nil {
		t.Errorf("Run returned %v, want nil", err)
	}
}

func TestShutdownRefusesNewConnections(t *testing.T) {
	server := startSlowRequest(t, testShutdownTimeout)

	server.shutdown()
	<-server.stopping

	conn, err := net.Dial("tcp", server.address)
	if err == nil {
		conn.Close()
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Errorf("Dial during shutdown returned %v, want connection refused", err)
	}
}

func TestShutdownTimeoutClosesConnectionAndReturnsError(t *testing.T) {
	server := startSlowRequest(t, 10*time.Millisecond)

	server.shutdown()

	if err := <-server.result; !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Run returned %v, want context.DeadlineExceeded", err)
	}
	// The handler is still held, so only a closed connection can end this.
	if got := <-server.reply; got.err == nil {
		t.Errorf("reply = %+v, want a closed connection", got)
	}
}

func TestUnknownPathsAndWrongMethodsAnswerInTheEnvelope(t *testing.T) {
	base := startServer(t, httpserver.NewRouter(discard))

	tests := []struct {
		method, path, allow, want string
		status                    int
	}{
		{http.MethodGet, "/nope", "", `{"success":false,"data":null,"error":"not found"}`, http.StatusNotFound},
		{http.MethodPost, "/healthz", "GET", `{"success":false,"data":null,"error":"method not allowed"}`,
			http.StatusMethodNotAllowed},
	}
	for _, test := range tests {
		res, body := send(t, test.method, base+test.path)

		if res.StatusCode != test.status || body != test.want+"\n" {
			t.Errorf("%s %s = %d %q, want %d %s", test.method, test.path, res.StatusCode, body, test.status, test.want)
		}
		if got := res.Header.Get("Allow"); got != test.allow {
			t.Errorf("%s %s: Allow = %q, want %q", test.method, test.path, got, test.allow)
		}
	}
}

func TestAPanickingHandlerAnswersAGenericErrorAndIsLogged(t *testing.T) {
	var logs strings.Builder
	router := httpserver.NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)))
	router.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("secret detail") })
	server := httptest.NewServer(router)
	defer server.Close()

	res, body := send(t, http.MethodGet, server.URL+"/panic")
	server.Close() // the handler has finished writing its log

	want := `{"success":false,"data":null,"error":"something went wrong"}` + "\n"
	if res.StatusCode != http.StatusInternalServerError || body != want {
		t.Errorf("response = %d %q, want 500 %q", res.StatusCode, body, want)
	}
	for _, detail := range []string{"secret detail", `"method":"GET"`, `"path":"/panic"`, "httpserver_test.go"} {
		if !strings.Contains(logs.String(), detail) {
			t.Errorf("log = %s, want %s", logs.String(), detail)
		}
	}
}

func TestAPanicAfterTheAnswerStartedCutsTheConnection(t *testing.T) {
	router := httpserver.NewRouter(discard)
	router.Get("/panic", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "partial")
		panic("too late to answer")
	})
	base := startServer(t, router)

	if got := get(base + "/panic"); got.err == nil {
		t.Errorf("reply = %+v, want a broken connection", got)
	}
}

func TestTheRequestAndLaterDrainsShareOneShutdownTimeout(t *testing.T) {
	const timeout, held = time.Second, 200 * time.Millisecond
	entered := make(chan struct{})
	release := make(chan struct{})
	router := httpserver.NewRouter(discard)
	router.Get("/slow", func(http.ResponseWriter, *http.Request) {
		close(entered)
		<-release
	})
	listener := watch(listen(t))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var started time.Time
	var left time.Duration
	drain := func(ctx context.Context) error {
		deadline, _ := ctx.Deadline()
		left = deadline.Sub(started)
		return nil
	}
	result := make(chan error, 1)
	go func() { result <- httpserver.Run(ctx, listener, router, timeout, drain) }()
	replies := make(chan reply, 1)
	go func() { replies <- get("http://" + listener.Addr().String() + "/slow") }()
	<-entered

	started = time.Now()
	cancel()
	<-listener.closed
	time.Sleep(held) // the request's share of the budget
	close(release)

	if err := <-result; err != nil {
		t.Fatalf("Run returned %v, want nil", err)
	}
	// A budget of its own would end timeout after the requests did.
	if left <= 0 || left >= timeout+held/2 {
		t.Errorf("the drain's deadline is %v after shutdown began, want %v", left, timeout)
	}
	<-replies
}

func TestRunDrainsAndReportsTheFailureWhenServingFails(t *testing.T) {
	listener := listen(t)
	if err := listener.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	failed := errors.New("drain failed")

	err := httpserver.Run(t.Context(), listener, httpserver.NewRouter(discard), testShutdownTimeout,
		func(context.Context) error { return failed })

	if !errors.Is(err, net.ErrClosed) || !errors.Is(err, failed) {
		t.Errorf("Run returned %v, want both failures", err)
	}
}
