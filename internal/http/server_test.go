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

// TestWriteInternalNilErrorStillReturns500 covers writeInternal with a nil
// error: it still returns the generic 500 envelope and does not log.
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

// TestRunPreCancelledContextReturns covers SPEC §4.1 R5 / AC-5: Run with a
// pre-cancelled context returns without hanging (no real request is served).
func TestRunPreCancelledContextReturns(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	mux := http.NewServeMux()
	err := Run(ctx, "127.0.0.1:0", mux)
	if err != nil && err != http.ErrServerClosed {
		t.Fatalf("Run returned unexpected error: %v", err)
	}
}

// TestServePreCancelledContextReturns covers SPEC §4.1 R5 / AC-5: serve with a
// pre-cancelled context must return without hanging and without serving a
// request. Bind 127.0.0.1:0, cancel before calling serve, assert it returns.
func TestServePreCancelledContextReturns(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancelled before serve

	served := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(served)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- serve(ctx, ln, handler)
	}()

	select {
	case err := <-serveErr:
		if err != nil && err != http.ErrServerClosed {
			t.Fatalf("serve returned unexpected error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not return with pre-cancelled context")
	}

	// No request should have been served.
	select {
	case <-served:
		t.Fatal("request was served despite pre-cancelled context")
	case <-time.After(100 * time.Millisecond):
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

// TestContentTypeMediaTypeTable covers SPEC §4.1 R2 / AC-2: the Content-Type
// gate uses mime.ParseMediaType, so case and parameters are accepted while
// application/json-evil, text/plain, and malformed headers are rejected with
// the 415 unsupported_media_type envelope. Empty bodies require no content-type.
func TestContentTypeMediaTypeTable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/echo", withMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	tests := []struct {
		name        string
		contentType string
		body        string
		wantCode    int
	}{
		{"application/json", "application/json", `{"a":1}`, http.StatusOK},
		{"mixed case", "Application/JSON", `{"a":1}`, http.StatusOK},
		{"with charset parameter", "application/json; charset=utf-8", `{"a":1}`, http.StatusOK},
		{"json-evil suffix rejected", "application/json-evil", `{"a":1}`, http.StatusUnsupportedMediaType},
		{"text/plain rejected", "text/plain", `hello`, http.StatusUnsupportedMediaType},
		{"malformed charset parameter rejected", "application/json; charset=", `{"a":1}`, http.StatusUnsupportedMediaType},
		{"empty body no requirement", "", "", http.StatusOK},
		{"empty body with non-json content type", "text/plain", "", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := http.NewRequest(http.MethodPost, "/api/echo", strings.NewReader(tt.body))
			r.Host = "127.0.0.1:8080"
			if tt.contentType != "" {
				r.Header.Set("Content-Type", tt.contentType)
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)

			if w.Code != tt.wantCode {
				t.Fatalf("expected %d, got %d body=%s", tt.wantCode, w.Code, w.Body.String())
			}

			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("response not json: %s", w.Body.String())
			}
			if tt.wantCode == http.StatusOK {
				if got, _ := body["ok"].(bool); !got {
					t.Fatalf("expected ok=true, got %v", got)
				}
				return
			}
			errObj, _ := body["error"].(map[string]any)
			code, _ := errObj["code"].(string)
			if code != "unsupported_media_type" {
				t.Fatalf("expected unsupported_media_type, got %q", code)
			}
		})
	}
}

// TestSignalContext covers SignalContext returning a context that is cancelled
// when the cancel function is invoked.
func TestSignalContext(t *testing.T) {
	ctx, cancel := SignalContext()
	if ctx == nil {
		t.Fatal("expected non-nil context")
	}
	cancel()
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("context was not cancelled")
	}
}

// TestHostAllowedEmptyHost covers hostAllowed returning false for an empty
// Host header (no hostname to allowlist).
func TestHostAllowedEmptyHost(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/api/taxonomy", nil)
	r.Host = ""
	if hostAllowed(r) {
		t.Fatal("expected hostAllowed to reject empty Host")
	}
}

// TestWriteJSONEncodeFailure covers writeJSON logging an encode failure
// without panicking when the value cannot be encoded (e.g. a channel).
func TestWriteJSONEncodeFailure(t *testing.T) {
	oldWriter := log.Writer()
	buf := &bytes.Buffer{}
	log.SetOutput(buf)
	defer log.SetOutput(oldWriter)

	w := httptest.NewRecorder()
	ch := make(chan int)
	writeJSON(w, http.StatusOK, ch)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status to remain 200, got %d", w.Code)
	}
	got := buf.String()
	if !strings.Contains(got, "write json:") {
		t.Fatalf("expected log to contain 'write json:', got %q", got)
	}
}
