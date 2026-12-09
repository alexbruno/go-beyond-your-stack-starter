package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// Provider is the consumer-owned LLM provider seam. Generate returns the raw
// assistant text (already limited to 64 KiB) or a typed safe error.
type Provider interface {
	Generate(ctx context.Context, system, user string) (string, error)
}

// ErrCategory is a safe, machine-readable category for provider failures.
// It never leaks keys, headers, or raw provider bodies.
type ErrCategory string

const (
	ErrAuth        ErrCategory = "auth"             // 401/403
	ErrRateLimit   ErrCategory = "rate_limit"       // 429
	ErrServer      ErrCategory = "server"           // 5xx
	ErrProvider    ErrCategory = "provider"         // other non-2xx / malformed
	ErrTimeout     ErrCategory = "timeout"          // context deadline / client timeout
	ErrInvalidResp ErrCategory = "invalid_response" // empty or unparseable text
)

// ProviderError is a typed safe error returned by provider adapters.
type ProviderError struct {
	Category ErrCategory
	Message  string
}

func (e ProviderError) Error() string {
	return fmt.Sprintf("agent provider %s: %s", e.Category, e.Message)
}

// IsProviderError reports whether err is (or wraps) a ProviderError.
func IsProviderError(err error) bool {
	var pe ProviderError
	return errors.As(err, &pe)
}

// CategoryOf extracts the ErrCategory from an error, defaulting to ErrProvider.
func CategoryOf(err error) ErrCategory {
	var pe ProviderError
	if errors.As(err, &pe) {
		return pe.Category
	}
	return ErrProvider
}

// clientTimeout is the per-request HTTP client timeout (SPEC §5/C5: 20 s).
const clientTimeout = 20 * time.Second

// maxBodyBytes caps the provider response body at 1 MiB.
const maxBodyBytes = 1 << 20

// maxTextBytes caps the returned AI text at 64 KiB.
const maxTextBytes = 64 * 1024

// httpClient is an injectable HTTP client for tests.
// CheckRedirect returns http.ErrUseLastResponse so redirects (307/308) are
// never followed: the response surfaces as an error and API-key headers are
// not re-sent to the redirect target.
var httpClient = &http.Client{
	Timeout: clientTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// doRequest performs a POST with a JSON body, enforcing the body size limit
// and returning the body bytes (capped) or a typed ProviderError.
func doRequest(ctx context.Context, method, urlStr string, body io.Reader, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, urlStr, body)
	if err != nil {
		return nil, ProviderError{Category: ErrProvider, Message: err.Error()}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		// Only true deadline/context timeouts are categorized as ErrTimeout.
		// Other network errors (connection refused, DNS failure, etc.) are
		// ErrProvider with a generic message that leaks no details.
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ProviderError{Category: ErrTimeout, Message: "AI request timed out"}
		}
		if netErr, ok := err.(interface{ Timeout() bool }); ok && netErr.Timeout() {
			return nil, ProviderError{Category: ErrTimeout, Message: "AI request timed out"}
		}
		return nil, ProviderError{Category: ErrProvider, Message: "AI request failed"}
	}
	defer resp.Body.Close()

	// Limit the provider response body to 1 MiB. Read one extra byte to
	// detect oversize responses.
	limited := io.LimitReader(resp.Body, maxBodyBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, ProviderError{Category: ErrProvider, Message: "failed to read provider response"}
	}
	if len(data) > maxBodyBytes {
		return nil, ProviderError{Category: ErrProvider, Message: "provider response exceeds 1 MiB"}
	}

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, ProviderError{Category: ErrAuth, Message: "AI authentication failed"}
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, ProviderError{Category: ErrRateLimit, Message: "AI provider rate limited"}
	case resp.StatusCode >= 500:
		return nil, ProviderError{Category: ErrServer, Message: "AI provider server error"}
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, ProviderError{Category: ErrProvider, Message: fmt.Sprintf("provider returned status %d", resp.StatusCode)}
	}

	return data, nil
}

// extractText is implemented per provider to pull the assistant text from the
// raw response body.
type extractTextFunc func([]byte) (string, error)

// truncateUTF8 cuts text at a UTF-8 rune boundary so the result is valid
// UTF-8 and never longer than max bytes. It cuts at max and backs up at most
// utf8.UTFMax-1 bytes while the cut lands on a continuation byte.
func truncateUTF8(text string, max int) string {
	if len(text) <= max {
		return text
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// generateJSON performs the request and extracts text, enforcing the 64 KiB
// text limit and returning ErrInvalidResp on empty text.
func generateJSON(ctx context.Context, urlStr string, body io.Reader, headers map[string]string, extract extractTextFunc) (string, error) {
	data, err := doRequest(ctx, http.MethodPost, urlStr, body, headers)
	if err != nil {
		return "", err
	}
	text, err := extract(data)
	if err != nil {
		return "", ProviderError{Category: ErrInvalidResp, Message: err.Error()}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ProviderError{Category: ErrInvalidResp, Message: "empty provider response text"}
	}
	text = truncateUTF8(text, maxTextBytes)
	return text, nil
}

// AdapterName returns a short provider label for logging (safe, no secrets).
func AdapterName(p ProviderID) string {
	switch p {
	case ProviderGemini:
		return "gemini"
	case ProviderAnthropic:
		return "anthropic"
	case ProviderOpenAI:
		return "openai"
	case ProviderCustom:
		return "custom"
	default:
		return "unknown"
	}
}

// NewProvider builds a Provider from a Config. The Config must already be
// validated (Custom requires a normalized BaseURL).
func NewProvider(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case ProviderGemini:
		return Gemini{APIKey: cfg.APIKey, Model: cfg.Model}, nil
	case ProviderAnthropic:
		return Anthropic{APIKey: cfg.APIKey, Model: cfg.Model}, nil
	case ProviderOpenAI:
		return OpenAI{APIKey: cfg.APIKey, Model: cfg.Model}, nil
	case ProviderCustom:
		base, err := NormalizeBaseURL(cfg.BaseURL)
		if err != nil {
			return nil, ProviderError{Category: ErrProvider, Message: "invalid custom base URL: " + err.Error()}
		}
		return Custom{APIKey: cfg.APIKey, Model: cfg.Model, BaseURL: base}, nil
	default:
		return nil, ProviderError{Category: ErrProvider, Message: "unknown provider: " + string(cfg.Provider)}
	}
}
