package agent

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

// ProviderID identifies an AI provider.
type ProviderID string

const (
	ProviderGemini    ProviderID = "gemini"
	ProviderAnthropic ProviderID = "anthropic"
	ProviderOpenAI    ProviderID = "openai"
	ProviderCustom    ProviderID = "custom"
)

// validProviders is the complete set of supported providers.
var validProviders = map[ProviderID]struct{}{
	ProviderGemini:    {},
	ProviderAnthropic: {},
	ProviderOpenAI:    {},
	ProviderCustom:    {},
}

// IsValid reports whether p is a supported provider.
func (p ProviderID) IsValid() bool {
	_, ok := validProviders[p]
	return ok
}

// Config is the persisted agent configuration (apiKey never leaves data/).
type Config struct {
	Version  int        `json:"version"`
	Provider ProviderID `json:"provider"`
	APIKey   string     `json:"apiKey"`
	Model    string     `json:"model"`
	BaseURL  string     `json:"baseUrl,omitempty"`
}

// SafeConfig is the config surface safe to expose in HTTP responses/logs.
// It never includes the API key.
type SafeConfig struct {
	Configured bool       `json:"configured"`
	Provider   ProviderID `json:"provider,omitempty"`
	Model      string     `json:"model,omitempty"`
	BaseURL    string     `json:"baseUrl,omitempty"`
}

// ProviderInfo describes one provider's metadata for the UI.
type ProviderInfo struct {
	ID              ProviderID `json:"id"`
	Label           string     `json:"label"`
	DefaultModel    string     `json:"defaultModel"`
	RicherModel     string     `json:"richerModel"`
	RequiresBaseURL bool       `json:"requiresBaseUrl"`
}

// Status is the GET /api/agent/status response.
type Status struct {
	SafeConfig
	Fingerprint string         `json:"fingerprint"`
	Providers   []ProviderInfo `json:"providers"`
}

// DefaultModels returns the provider metadata table.
func DefaultModels() []ProviderInfo {
	return []ProviderInfo{
		{ID: ProviderGemini, Label: "Gemini", DefaultModel: "gemini-4-hydrogen", RicherModel: "gemini-4-neon", RequiresBaseURL: false},
		{ID: ProviderAnthropic, Label: "Anthropic", DefaultModel: "claude-haiku-5-5", RicherModel: "claude-sonnet-5-5", RequiresBaseURL: false},
		{ID: ProviderOpenAI, Label: "OpenAI", DefaultModel: "gpt-6-luna", RicherModel: "gpt-6.1-terra", RequiresBaseURL: false},
		{ID: ProviderCustom, Label: "Custom (OpenAI-compatible)", DefaultModel: "", RicherModel: "", RequiresBaseURL: true},
	}
}

// ProviderMetadata returns metadata for a single provider, or nil if unknown.
func ProviderMetadata(id ProviderID) *ProviderInfo {
	for _, m := range DefaultModels() {
		if m.ID == id {
			return &m
		}
	}
	return nil
}

// defaultModelFor returns the default model for a built-in provider, or "" for Custom.
func defaultModelFor(p ProviderID) string {
	switch p {
	case ProviderGemini:
		return "gemini-4-hydrogen"
	case ProviderAnthropic:
		return "claude-haiku-5-5"
	case ProviderOpenAI:
		return "gpt-6-luna"
	default:
		return ""
	}
}

// richerModelFor returns the richer model suggestion for a built-in provider, or "".
func richerModelFor(p ProviderID) string {
	switch p {
	case ProviderGemini:
		return "gemini-4-neon"
	case ProviderAnthropic:
		return "claude-sonnet-5-5"
	case ProviderOpenAI:
		return "gpt-6.1-terra"
	default:
		return ""
	}
}

// Input is the agent input built from a single service snapshot (profile +
// path under one RLock). The agent package does not import the service layer.
type Input struct {
	Profile    domain.Profile     `json:"profile"`
	Path       domain.PathView    `json:"path"`
	Adaptation *AdaptationSummary `json:"adaptation,omitempty"` // optional, replan only
}

// AdaptationSummary summarizes a path adaptation for replanning.
type AdaptationSummary struct {
	Added             int `json:"added"`
	Removed           int `json:"removed"`
	KeptCompleted     int `json:"keptCompleted"`
	ArchivedCompleted int `json:"archivedCompleted"`
}

// PlanStep is one step of a learning plan result.
type PlanStep struct {
	Skill        domain.Skill `json:"skill"`
	Path         []string     `json:"path"`
	StudyFocus   string       `json:"studyFocus"`
	Exercise     string       `json:"exercise"`
	MasteryCheck string       `json:"masteryCheck"`
}

// PlanResult is the personalized plan result.
type PlanResult struct {
	Mode             string     `json:"mode"` // "ai" | "fallback"
	FallbackReason   string     `json:"fallbackReason,omitempty"`
	Fingerprint      string     `json:"fingerprint"`
	Summary          string     `json:"summary"`
	Steps            []PlanStep `json:"steps"`
	MiniProject      string     `json:"miniProject"`
	MasteryCheck     string     `json:"masteryCheck"`
	NextStepGuidance string     `json:"nextStepGuidance"`
}

// Suggestion is one goal-to-skill suggestion.
type Suggestion struct {
	Skill     domain.Skill `json:"skill"`
	Path      []string     `json:"path"`
	Rationale string       `json:"rationale"`
}

// SuggestionsResult is the goal-to-skill suggestions result.
type SuggestionsResult struct {
	Mode           string       `json:"mode"`
	FallbackReason string       `json:"fallbackReason,omitempty"`
	Suggestions    []Suggestion `json:"suggestions"`
}

// ReplanResult is the adaptive replanning result.
type ReplanResult struct {
	Mode           string `json:"mode"`
	FallbackReason string `json:"fallbackReason,omitempty"`
	Summary        string `json:"summary"`
	Impact         string `json:"impact"`
	NextFocus      string `json:"nextFocus"`
}

// ValidationError is a typed, safe-to-surface config validation error.
type ValidationError struct {
	Code    string
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// ValidateConfig checks and normalizes a client-submitted config for save.
// It returns the normalized Config (trimmed model/key/base URL, default model
// applied, key retention resolved, Custom base URL normalized). existingProvider/
// existingKey are the currently stored provider and key. An empty apiKey keeps
// the existing key only when the provider is unchanged; otherwise it is a
// missing_api_key error.
func ValidateConfig(c Config, existingProvider ProviderID, existingKey string) (Config, error) {
	// Trim all user-supplied string fields before validation.
	c.Provider = ProviderID(strings.TrimSpace(string(c.Provider)))
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.Model = strings.TrimSpace(c.Model)
	c.BaseURL = strings.TrimSpace(c.BaseURL)

	if !c.Provider.IsValid() {
		return Config{}, ValidationError{Code: "invalid_provider", Field: "provider", Message: "provider must be gemini, anthropic, openai or custom"}
	}

	// Base URL: built-ins reject a non-empty value; Custom requires a valid one.
	if c.Provider != ProviderCustom {
		if c.BaseURL != "" {
			return Config{}, ValidationError{Code: "invalid_base_url", Field: "baseUrl", Message: "built-in providers do not accept a base URL"}
		}
	} else {
		if err := validateBaseURL(c.BaseURL); err != nil {
			return Config{}, err
		}
		var err error
		c.BaseURL, err = NormalizeBaseURL(c.BaseURL)
		if err != nil {
			return Config{}, err
		}
	}

	// Model: default for built-ins when empty; required for Custom.
	if c.Provider == ProviderCustom {
		if c.Model == "" {
			return Config{}, ValidationError{Code: "invalid_model", Field: "model", Message: "model is required for custom provider"}
		}
	} else if c.Model == "" {
		c.Model = defaultModelFor(c.Provider)
	}

	// Model validation (post-trim, post-default). Empty is handled above
	// (Custom errors, built-ins get a default); everything below rejects
	// malformed names for every provider.
	if err := validateModel(c.Provider, c.Model); err != nil {
		return Config{}, err
	}

	// API key: empty keeps the existing key only for the same provider; otherwise missing.
	if c.APIKey == "" {
		if c.Provider != existingProvider || existingKey == "" {
			return Config{}, ValidationError{Code: "missing_api_key", Field: "apiKey", Message: "API key is required"}
		}
		// keep existing key
		c.APIKey = existingKey
	}

	return c, nil
}

// IsConfigured reports whether a config is valid and complete: valid provider,
// non-empty model and API key, and (for Custom) a non-empty base URL.
func IsConfigured(cfg Config) bool {
	if !cfg.Provider.IsValid() {
		return false
	}
	if strings.TrimSpace(cfg.APIKey) == "" || strings.TrimSpace(cfg.Model) == "" {
		return false
	}
	if cfg.Provider == ProviderCustom {
		if strings.TrimSpace(cfg.BaseURL) == "" {
			return false
		}
		if err := validateBaseURL(cfg.BaseURL); err != nil {
			return false
		}
	}
	return true
}

// validateBaseURL checks a Custom provider base URL: http/https scheme, no
// userinfo/query/fragment. A path is allowed and preserved (e.g. /v1).
func validateBaseURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ValidationError{Code: "invalid_base_url", Field: "baseUrl", Message: "base URL is required for custom provider"}
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ValidationError{Code: "invalid_base_url", Field: "baseUrl", Message: "invalid base URL"}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ValidationError{Code: "invalid_base_url", Field: "baseUrl", Message: "base URL scheme must be http or https"}
	}
	if u.User != nil {
		return ValidationError{Code: "invalid_base_url", Field: "baseUrl", Message: "base URL must not contain userinfo"}
	}
	if u.RawQuery != "" {
		return ValidationError{Code: "invalid_base_url", Field: "baseUrl", Message: "base URL must not contain a query string"}
	}
	if u.Fragment != "" {
		return ValidationError{Code: "invalid_base_url", Field: "baseUrl", Message: "base URL must not contain a fragment"}
	}
	// Require a non-empty host: "https://" and "http:///foo" must be rejected.
	if u.Host == "" || u.Hostname() == "" {
		return ValidationError{Code: "invalid_base_url", Field: "baseUrl", Message: "base URL must include a non-empty host"}
	}
	return nil
}

// validateModel checks a model name after trimming and default application.
// Whitespace, Unicode control characters, '?', '#', and names longer than
// 200 runes are rejected for every provider. Gemini additionally rejects '/'
// because its model is a path segment in the endpoint URL; Custom/OpenAI/
// Anthropic may use "provider/model" style names that are body-encoded.
func validateModel(provider ProviderID, model string) error {
	if utf8.RuneCountInString(model) > 200 {
		return ValidationError{Code: "invalid_model", Field: "model", Message: "model name must not exceed 200 runes"}
	}
	for _, r := range model {
		switch {
		case unicode.IsSpace(r):
			return ValidationError{Code: "invalid_model", Field: "model", Message: "model name must not contain whitespace"}
		case unicode.IsControl(r):
			return ValidationError{Code: "invalid_model", Field: "model", Message: "model name must not contain control characters"}
		case r == '?', r == '#':
			return ValidationError{Code: "invalid_model", Field: "model", Message: "model name must not contain '?' or '#'"}
		}
	}
	if provider == ProviderGemini && strings.ContainsRune(model, '/') {
		return ValidationError{Code: "invalid_model", Field: "model", Message: "gemini model must not contain '/'; it is a path segment"}
	}
	return nil
}

// NormalizeBaseURL trims whitespace and a trailing slash from a Custom base
// URL so the /chat/completions suffix can be appended deterministically. The
// scheme, host, port, and path are preserved. Returns an error for invalid
// input.
func NormalizeBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if err := validateBaseURL(trimmed); err != nil {
		return "", err
	}
	u, _ := url.Parse(trimmed)
	scheme := u.Scheme
	if scheme == "" {
		scheme = "https"
	}
	host := u.Host
	if u.Scheme == "" {
		// No scheme: treat the whole thing as host:port/path.
		host = strings.TrimSuffix(trimmed, "/")
	} else {
		host = u.Scheme + "://" + u.Host
	}
	// Preserve the path, trim only a trailing slash.
	path := strings.TrimSuffix(u.Path, "/")
	if path == "" {
		path = "/"
	}
	return strings.TrimSuffix(host+path, "/"), nil
}
