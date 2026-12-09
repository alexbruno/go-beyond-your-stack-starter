package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func sentinelKey() string {
	return "sentinel-test-key-do-not-log"
}

func TestGeminiAdapter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1beta/models/gemini-4-hydrogen:generateContent" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != sentinelKey() {
			t.Errorf("unexpected api key header")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		contents, _ := body["contents"].([]any)
		if len(contents) != 1 {
			t.Fatalf("expected 1 content, got %d", len(contents))
		}
		parts, _ := contents[0].(map[string]any)["parts"].([]any)
		text, _ := parts[0].(map[string]any)["text"].(string)
		if !strings.Contains(text, "system instruction") || !strings.Contains(text, "user prompt") {
			t.Errorf("expected combined system+user text, got %q", text)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"gemini plan text"}]}}]}`))
	}))
	defer srv.Close()

	p := Gemini{APIKey: sentinelKey(), Model: "gemini-4-hydrogen", endpoint: srv.URL + "/v1beta/models/gemini-4-hydrogen:generateContent"}
	text, err := p.Generate(context.Background(), "system instruction", "user prompt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if text != "gemini plan text" {
		t.Fatalf("expected gemini plan text, got %q", text)
	}
}

func TestAnthropicAdapter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != sentinelKey() {
			t.Errorf("unexpected x-api-key")
		}
		if r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("unexpected anthropic-version")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msgs, _ := body["messages"].([]any)
		first, _ := msgs[0].(map[string]any)
		content, _ := first["content"].([]any)
		c0, _ := content[0].(map[string]any)
		if c0["text"] != "user prompt" {
			t.Errorf("expected user text, got %v", c0["text"])
		}
		if body["system"] != "system instruction" {
			t.Errorf("expected system field, got %v", body["system"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"anthropic plan text"}]}`))
	}))
	defer srv.Close()

	p := Anthropic{APIKey: sentinelKey(), Model: "claude-haiku-5-5", endpoint: srv.URL}
	text, err := p.Generate(context.Background(), "system instruction", "user prompt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if text != "anthropic plan text" {
		t.Fatalf("expected anthropic plan text, got %q", text)
	}
	// empty content => invalid response
	if _, err := extractAnthropicText([]byte(`{"content":[]}`)); err == nil {
		t.Fatal("expected invalid response for empty content")
	}
}

func TestOpenAIAdapter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+sentinelKey() {
			t.Errorf("unexpected authorization header")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msgs, _ := body["messages"].([]any)
		if len(msgs) != 2 {
			t.Fatalf("expected 2 messages, got %d", len(msgs))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"openai plan text"}}]}`))
	}))
	defer srv.Close()

	p := OpenAI{APIKey: sentinelKey(), Model: "gpt-6-luna", endpoint: srv.URL + "/v1/chat/completions"}
	text, err := p.Generate(context.Background(), "system instruction", "user prompt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if text != "openai plan text" {
		t.Fatalf("expected openai plan text, got %q", text)
	}
}

func TestCustomAdapter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+sentinelKey() {
			t.Errorf("unexpected authorization header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"custom plan text"}}]}`))
	}))
	defer srv.Close()

	p := Custom{APIKey: sentinelKey(), Model: "my-model", BaseURL: srv.URL}
	text, err := p.Generate(context.Background(), "system instruction", "user prompt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if text != "custom plan text" {
		t.Fatalf("expected custom plan text, got %q", text)
	}
}

func TestProviderErrors(t *testing.T) {
	// 401 -> auth
	srv401 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
	}))
	defer srv401.Close()
	p := OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srv401.URL}
	if _, err := p.Generate(context.Background(), "s", "u"); err == nil || CategoryOf(err) != ErrAuth {
		t.Fatalf("expected auth error, got %v", err)
	}

	// 429 -> rate_limit
	srv429 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv429.Close()
	p = OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srv429.URL}
	if _, err := p.Generate(context.Background(), "s", "u"); err == nil || CategoryOf(err) != ErrRateLimit {
		t.Fatalf("expected rate_limit error, got %v", err)
	}

	// 500 -> server
	srv500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv500.Close()
	p = OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srv500.URL}
	if _, err := p.Generate(context.Background(), "s", "u"); err == nil || CategoryOf(err) != ErrServer {
		t.Fatalf("expected server error, got %v", err)
	}

	// empty text -> invalid_response
	srvEmpty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer srvEmpty.Close()
	p = OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srvEmpty.URL}
	if _, err := p.Generate(context.Background(), "s", "u"); err == nil || CategoryOf(err) != ErrInvalidResp {
		t.Fatalf("expected invalid_response error, got %v", err)
	}

	// non-JSON -> invalid_response
	srvBad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`not json`))
	}))
	defer srvBad.Close()
	p = OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srvBad.URL}
	if _, err := p.Generate(context.Background(), "s", "u"); err == nil || CategoryOf(err) != ErrInvalidResp {
		t.Fatalf("expected invalid_response error for non-json, got %v", err)
	}
}

func TestProviderTimeout(t *testing.T) {
	// Server that never responds -> client timeout.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Consume the request body so the server starts its background read,
		// which detects client disconnect and cancels r.Context(). Without
		// this, an unread non-nil body prevents the background read from
		// starting, so r.Context().Done() never fires and srv.Close() blocks
		// for the full 10s timer.
		_, _ = io.ReadAll(r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"x"}}]}`))
	}))
	defer srv.Close()
	shortClient := httpClient
	httpClient = &http.Client{Timeout: 50 * time.Millisecond}
	defer func() { httpClient = shortClient }()

	p := OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srv.URL}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := p.Generate(ctx, "s", "u"); err == nil || CategoryOf(err) != ErrTimeout {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestProviderNonTimeoutNetworkError(t *testing.T) {
	// Start then close the server so connections are refused (not a timeout).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"x"}}]}`))
	}))
	srv.Close() // closed => connection refused on next request

	p := OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srv.URL}
	if _, err := p.Generate(context.Background(), "s", "u"); err == nil || CategoryOf(err) != ErrProvider {
		t.Fatalf("expected provider error (connection refused), got %v", err)
	}
}

func TestProviderOversizedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Write > 1 MiB body.
		big := strings.Repeat("a", maxBodyBytes+10)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"` + big + `"}}]}`))
	}))
	defer srv.Close()
	p := OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srv.URL}
	if _, err := p.Generate(context.Background(), "s", "u"); err == nil || CategoryOf(err) != ErrProvider {
		t.Fatalf("expected oversized provider error, got %v", err)
	}
}

func TestNewProvider(t *testing.T) {
	_, err := NewProvider(Config{Provider: ProviderGemini, APIKey: "k", Model: "m"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, err = NewProvider(Config{Provider: ProviderCustom, APIKey: "k", Model: "m", BaseURL: "https://example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, err = NewProvider(Config{Provider: ProviderCustom, APIKey: "k", Model: "m", BaseURL: "https://user@example.com"})
	if err == nil {
		t.Fatal("expected error for userinfo base URL")
	}
	_, err = NewProvider(Config{Provider: ProviderID("nope"), APIKey: "k", Model: "m"})
	if err == nil {
		t.Fatal("expected error for unknown provider")
	}
}

// TestHTTPClientNoRedirect asserts that a 307/308 redirect is never followed:
// httpClient returns an error (CheckRedirect -> http.ErrUseLastResponse) and
// the redirect target is never hit, so API-key headers are not re-sent.
// It uses the real package httpClient, which carries the redirect policy.
func TestHTTPClientNoRedirect(t *testing.T) {
	secondHit := false
	secondSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondHit = true
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"unreachable"}}]}`))
	}))
	defer secondSrv.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Connection: close so the aborted redirect response does not leave a
		// keep-alive connection open that would block srv.Close().
		w.Header().Set("Connection", "close")
		http.Redirect(w, r, secondSrv.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	p := OpenAI{APIKey: sentinelKey(), Model: "m", endpoint: srv.URL + "/v1/chat/completions"}
	if _, err := p.Generate(context.Background(), "s", "u"); err == nil {
		t.Fatal("expected error for 307 redirect, got nil")
	}
	if secondHit {
		t.Fatal("redirect was followed; second server received a request")
	}
}
