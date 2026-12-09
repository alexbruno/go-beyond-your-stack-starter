package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestWriteInternalLogsErrorAndReturns500 covers T-F.1: writeInternal logs the
// sanitized method/path/error and always returns the generic 500 envelope.
func TestWriteInternalLogsErrorAndReturns500(t *testing.T) {
	oldWriter := log.Writer()
	buf := &bytes.Buffer{}
	log.SetOutput(buf)
	defer log.SetOutput(oldWriter)

	r, _ := http.NewRequest(http.MethodGet, "/api/foo", nil)
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()

	writeInternal(w, r, errors.New("boom"))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("response not json: %s", w.Body.String())
	}
	errObj, _ := body["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	if code != "internal_error" {
		t.Fatalf("expected internal_error, got %q", code)
	}
	got := buf.String()
	if !strings.Contains(got, "internal error: GET /api/foo: boom") {
		t.Fatalf("expected log to contain method/path/error, got %q", got)
	}
}

// TestWriteInternalNilErrorStillReturns500 covers a call site where no error
// is available (e.g. a discarded writeJSON error): pass nil, still 500.
func TestWriteInternalNilErrorStillReturns500(t *testing.T) {
	oldWriter := log.Writer()
	buf := &bytes.Buffer{}
	log.SetOutput(buf)
	defer log.SetOutput(oldWriter)

	r, _ := http.NewRequest(http.MethodGet, "/api/bar", nil)
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()

	writeInternal(w, r, nil)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if buf.Len() != 0 {
		t.Fatalf("expected no log line for nil error, got %q", buf.String())
	}
}

// TestPanicBeforeWriteReturns500 covers T-F.3: a handler that panics before
// writing returns 500 internal_error.
func TestPanicBeforeWriteReturns500(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/panic", withMiddleware(func(w http.ResponseWriter, r *http.Request) {
		panic("kaboom")
	}))
	r, _ := http.NewRequest(http.MethodGet, "/panic", http.NoBody)
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d body=%s", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("response not json: %s", w.Body.String())
	}
	errObj, _ := body["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	if code != "internal_error" {
		t.Fatalf("expected internal_error, got %q", code)
	}
}

// TestPanicAfterWriteKeepsOriginalResponse covers T-F.3: a handler that writes
// 200 + body and then panics keeps the original response; no second response
// is appended because rec.wrote is true.
func TestPanicAfterWriteKeepsOriginalResponse(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/panic-after-write", withMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("hello world"))
		panic("boom")
	}))
	r, _ := http.NewRequest(http.MethodGet, "/panic-after-write", http.NoBody)
	r.Host = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if w.Body.String() != "hello world" {
		t.Fatalf("expected body 'hello world', got %q", w.Body.String())
	}
}

// TestServeGracefulShutdownWaitsForInFlight covers T-F.4: serve returns only
// after an in-flight request completes when the context is cancelled.
func TestServeGracefulShutdownWaitsForInFlight(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{})
	released := make(chan struct{})
	handlerDone := make(chan struct{})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-released
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
		close(handlerDone)
	})

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- serve(ctx, ln, handler)
	}()

	// Issue a request; the handler runs and blocks on released.
	req, err := http.NewRequest(http.MethodGet, "http://"+ln.Addr().String()+"/", nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	respDone := make(chan struct{})
	var resp *http.Response
	var respErr error
	go func() {
		resp, respErr = http.DefaultClient.Do(req)
		close(respDone)
	}()

	select {
	case <-started:
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("handler never started")
	}

	// Cancel while the request is in-flight; serve must keep draining it.
	cancel()
	// Release the handler so it can complete.
	close(released)

	select {
	case <-respDone:
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("response never arrived")
	}
	if respErr != nil {
		t.Fatalf("request failed: %v", respErr)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "ok" {
		t.Fatalf("expected body 'ok', got %q", string(body))
	}

	// serve returns only after the handler finishes and shutdown completes.
	select {
	case err := <-serveErr:
		if err != nil && err != http.ErrServerClosed {
			t.Fatalf("serve returned unexpected error: %v", err)
		}
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("serve did not return after handler finished")
	}

	// Listener is closed after shutdown.
	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("listener still accepting connections after shutdown")
	}
}

// fakeAddr returns a fixed String() so we can exercise every host shape,
// including "localhost" and "" which net.TCPAddr cannot represent.
type fakeAddr struct {
	s string
}

func (a fakeAddr) Network() string { return "tcp" }
func (a fakeAddr) String() string  { return a.s }

// TestBrowserURL covers T-F.5: browserURL renders the listener address as a
// clickable http URL, normalizing loopback hosts to "localhost" while
// preserving LAN and public hosts. IPv6 hosts are bracketed via JoinHostPort.
func TestBrowserURL(t *testing.T) {
	tests := []struct {
		name string
		addr net.Addr
		want string
	}{
		{"127.0.0.1:8080", &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, "http://localhost:8080"},
		{"localhost:8080", fakeAddr{"localhost:8080"}, "http://localhost:8080"},
		{"[::1]:8080", &net.TCPAddr{IP: net.ParseIP("::1"), Port: 8080}, "http://localhost:8080"},
		{"0.0.0.0:8080", &net.TCPAddr{IP: net.ParseIP("0.0.0.0"), Port: 8080}, "http://localhost:8080"},
		{":8080", fakeAddr{":8080"}, "http://localhost:8080"},
		{"192.168.1.5:8080", &net.TCPAddr{IP: net.ParseIP("192.168.1.5"), Port: 8080}, "http://192.168.1.5:8080"},
		{"[2001:db8::1]:8080", &net.TCPAddr{IP: net.ParseIP("2001:db8::1"), Port: 8080}, "http://[2001:db8::1]:8080"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := browserURL(tt.addr); got != tt.want {
				t.Fatalf("browserURL(%q) = %q, want %q", tt.addr.String(), got, tt.want)
			}
		})
	}
}
