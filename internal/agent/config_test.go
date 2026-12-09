package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultModels(t *testing.T) {
	models := DefaultModels()
	if len(models) != 4 {
		t.Fatalf("expected 4 providers, got %d", len(models))
	}
	byID := map[string]ProviderInfo{}
	for _, m := range models {
		byID[string(m.ID)] = m
	}
	if byID["gemini"].DefaultModel != "gemini-4-hydrogen" || byID["gemini"].RicherModel != "gemini-4-neon" {
		t.Fatalf("unexpected gemini models: %+v", byID["gemini"])
	}
	if byID["anthropic"].DefaultModel != "claude-haiku-5-5" || byID["anthropic"].RicherModel != "claude-sonnet-5-5" {
		t.Fatalf("unexpected anthropic models: %+v", byID["anthropic"])
	}
	if byID["openai"].DefaultModel != "gpt-6-luna" || byID["openai"].RicherModel != "gpt-6.1-terra" {
		t.Fatalf("unexpected openai models: %+v", byID["openai"])
	}
	if !byID["custom"].RequiresBaseURL {
		t.Fatal("custom should require base URL")
	}
	if byID["custom"].DefaultModel != "" {
		t.Fatal("custom default model should be empty")
	}
}

func TestProviderMetadata(t *testing.T) {
	if ProviderMetadata(ProviderGemini) == nil {
		t.Fatal("expected gemini metadata")
	}
	if ProviderMetadata(ProviderID("nope")) != nil {
		t.Fatal("expected nil for unknown provider")
	}
}

func TestValidateConfig(t *testing.T) {
	cases := []struct {
		name         string
		cfg          Config
		existingProv ProviderID
		existingKey  string
		wantCode     string
		wantModel    string
		wantKey      string
		wantBaseURL  string
		wantErr      bool
	}{
		{
			name:      "gemini valid, model defaults",
			cfg:       Config{Provider: ProviderGemini, APIKey: "sk-test", Model: ""},
			wantModel: "gemini-4-hydrogen",
			wantKey:   "sk-test",
		},
		{
			name:        "custom valid with base url",
			cfg:         Config{Provider: ProviderCustom, APIKey: "sk", Model: "my-model", BaseURL: "https://example.com"},
			wantModel:   "my-model",
			wantKey:     "sk",
			wantBaseURL: "https://example.com",
		},
		{
			name:        "custom valid with path base url",
			cfg:         Config{Provider: ProviderCustom, APIKey: "sk", Model: "my-model", BaseURL: "http://localhost:11434/v1"},
			wantModel:   "my-model",
			wantKey:     "sk",
			wantBaseURL: "http://localhost:11434/v1",
		},
		{
			name:        "custom valid with trailing slash stripped",
			cfg:         Config{Provider: ProviderCustom, APIKey: "sk", Model: "my-model", BaseURL: "https://example.com/v1/"},
			wantModel:   "my-model",
			wantKey:     "sk",
			wantBaseURL: "https://example.com/v1",
		},
		{
			name:        "custom already suffixed",
			cfg:         Config{Provider: ProviderCustom, APIKey: "sk", Model: "my-model", BaseURL: "https://example.com/chat/completions"},
			wantModel:   "my-model",
			wantKey:     "sk",
			wantBaseURL: "https://example.com/chat/completions",
		},
		{
			name:     "custom missing model",
			cfg:      Config{Provider: ProviderCustom, APIKey: "sk", BaseURL: "https://example.com"},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:     "custom missing base url",
			cfg:      Config{Provider: ProviderCustom, APIKey: "sk", Model: "m"},
			wantErr:  true,
			wantCode: "invalid_base_url",
		},
		{
			name:     "custom base url with userinfo",
			cfg:      Config{Provider: ProviderCustom, APIKey: "sk", Model: "m", BaseURL: "https://user:pass@example.com"},
			wantErr:  true,
			wantCode: "invalid_base_url",
		},
		{
			name:     "custom base url with query",
			cfg:      Config{Provider: ProviderCustom, APIKey: "sk", Model: "m", BaseURL: "https://example.com?x=1"},
			wantErr:  true,
			wantCode: "invalid_base_url",
		},
		{
			name:     "custom base url with fragment",
			cfg:      Config{Provider: ProviderCustom, APIKey: "sk", Model: "m", BaseURL: "https://example.com#frag"},
			wantErr:  true,
			wantCode: "invalid_base_url",
		},
		{
			name:     "built-in rejects base url",
			cfg:      Config{Provider: ProviderGemini, APIKey: "sk", Model: "", BaseURL: "https://example.com"},
			wantErr:  true,
			wantCode: "invalid_base_url",
		},
		{
			name:         "missing api key, no existing",
			cfg:          Config{Provider: ProviderGemini, APIKey: "", Model: ""},
			existingProv: ProviderGemini,
			wantErr:      true,
			wantCode:     "missing_api_key",
		},
		{
			name:         "empty api key keeps existing, same provider",
			cfg:          Config{Provider: ProviderGemini, APIKey: "", Model: ""},
			existingProv: ProviderGemini,
			existingKey:  "existing-key",
			wantModel:    "gemini-4-hydrogen",
			wantKey:      "existing-key",
		},
		{
			name:         "empty api key, different provider",
			cfg:          Config{Provider: ProviderOpenAI, APIKey: "", Model: ""},
			existingProv: ProviderGemini,
			existingKey:  "gemini-key",
			wantErr:      true,
			wantCode:     "missing_api_key",
		},
		{
			name:     "invalid provider",
			cfg:      Config{Provider: ProviderID("nope"), APIKey: "sk", Model: "m"},
			wantErr:  true,
			wantCode: "invalid_provider",
		},
		{
			name:      "padded model and key are trimmed",
			cfg:       Config{Provider: ProviderGemini, APIKey: "  sk-test  ", Model: "  gemini-4-hydrogen  "},
			wantModel: "gemini-4-hydrogen",
			wantKey:   "sk-test",
		},
		{
			name:        "padded custom base url is trimmed",
			cfg:         Config{Provider: ProviderCustom, APIKey: "  sk  ", Model: "  m  ", BaseURL: "  https://example.com/v1  "},
			wantModel:   "m",
			wantKey:     "sk",
			wantBaseURL: "https://example.com/v1",
		},
		{
			name:     "gemini model with whitespace",
			cfg:      Config{Provider: ProviderGemini, APIKey: "sk", Model: "gemini 4"},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:     "gemini model with control character",
			cfg:      Config{Provider: ProviderGemini, APIKey: "sk", Model: "gemini\x07"},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:     "gemini model with question mark",
			cfg:      Config{Provider: ProviderGemini, APIKey: "sk", Model: "gemini?x"},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:     "gemini model with hash",
			cfg:      Config{Provider: ProviderGemini, APIKey: "sk", Model: "gemini#x"},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:     "gemini model over 200 runes",
			cfg:      Config{Provider: ProviderGemini, APIKey: "sk", Model: strings.Repeat("a", 201)},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:     "gemini model rejects slash",
			cfg:      Config{Provider: ProviderGemini, APIKey: "sk", Model: "org/model"},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:        "custom model allows slash",
			cfg:         Config{Provider: ProviderCustom, APIKey: "sk", Model: "org/model", BaseURL: "https://example.com"},
			wantErr:     false,
			wantModel:   "org/model",
			wantKey:     "sk",
			wantBaseURL: "https://example.com",
		},
		{
			name:     "custom model with whitespace rejected",
			cfg:      Config{Provider: ProviderCustom, APIKey: "sk", Model: "org model", BaseURL: "https://example.com"},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:     "openai model with question mark rejected",
			cfg:      Config{Provider: ProviderOpenAI, APIKey: "sk", Model: "gpt?x"},
			wantErr:  true,
			wantCode: "invalid_model",
		},
		{
			name:      "anthropic model allows slash",
			cfg:       Config{Provider: ProviderAnthropic, APIKey: "sk", Model: "org/model"},
			wantErr:   false,
			wantModel: "org/model",
			wantKey:   "sk",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotCfg, err := ValidateConfig(tc.cfg, tc.existingProv, tc.existingKey)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error %s, got nil", tc.wantCode)
				}
				var ve ValidationError
				if ok := AsValidationErrorFunc(err, &ve); !ok || ve.Code != tc.wantCode {
					t.Fatalf("expected code %s, got %v", tc.wantCode, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			// model default applied for built-ins
			if gotCfg.Model != tc.wantModel {
				t.Fatalf("expected model %q, got %q", tc.wantModel, gotCfg.Model)
			}
			if gotCfg.APIKey != tc.wantKey {
				t.Fatalf("expected key %q, got %q", tc.wantKey, gotCfg.APIKey)
			}
			// base URL normalized for custom
			if tc.cfg.Provider == ProviderCustom && gotCfg.BaseURL != tc.wantBaseURL {
				t.Fatalf("expected baseURL %q, got %q", tc.wantBaseURL, gotCfg.BaseURL)
			}
		})
	}
}

func TestValidateBaseURL(t *testing.T) {
	cases := []struct {
		in   string
		err  bool
		code string
	}{
		{"https://", true, "invalid_base_url"},
		{"http:///foo", true, "invalid_base_url"},
		{"https://api.example.com/v1", false, ""},
		{"http://127.0.0.1:11434", false, ""},
		{"https://user@example.com", true, "invalid_base_url"},
		{"https://example.com?x=1", true, "invalid_base_url"},
		{"https://example.com#frag", true, "invalid_base_url"},
		{"ftp://example.com", true, "invalid_base_url"},
		{"not-a-url", true, "invalid_base_url"},
		{"", true, "invalid_base_url"},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			err := validateBaseURL(tc.in)
			if tc.err {
				if err == nil {
					t.Fatalf("expected error for %q, got nil", tc.in)
				}
				var ve ValidationError
				if ok := AsValidationErrorFunc(err, &ve); !ok || ve.Code != tc.code {
					t.Fatalf("expected code %s for %q, got %v", tc.code, tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.in, err)
			}
		})
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
		err  bool
	}{
		{"https://example.com/", "https://example.com", false},
		{"https://example.com", "https://example.com", false},
		{"http://localhost:8080/", "http://localhost:8080", false},
		{"http://localhost:11434/v1", "http://localhost:11434/v1", false},
		{"http://localhost:11434/v1/", "http://localhost:11434/v1", false},
		{"https://example.com/chat/completions", "https://example.com/chat/completions", false},
		{"https://example.com/chat/completions/", "https://example.com/chat/completions", false},
		{"https://user@example.com", "", true},
		{"ftp://example.com", "", true},
		{"not-a-url", "", true},
		{"", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := NormalizeBaseURL(tc.in)
			if tc.err {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got)
			}
		})
	}
}

// AsValidationErrorFunc mirrors domain.AsValidationError but takes a pointer
// so we can reuse it in this package's tests without importing domain.
func AsValidationErrorFunc(err error, ve *ValidationError) bool {
	if err == nil {
		return false
	}
	if e, ok := err.(ValidationError); ok {
		*ve = e
		return true
	}
	return false
}

func TestFileConfigStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	store := NewFileConfigStore(path)

	// missing => not configured
	cfg, configured, err := store.Load()
	if err != nil || configured {
		t.Fatalf("expected not configured, got cfg=%v configured=%v err=%v", cfg, configured, err)
	}

	// save
	cfg = Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: "gemini-4-hydrogen"}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}

	// file mode 0600
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600, got %o", fi.Mode().Perm())
	}

	// load back
	loaded, configured, err := store.Load()
	if err != nil || !configured {
		t.Fatalf("expected configured, got configured=%v err=%v", configured, err)
	}
	if loaded.APIKey != "sentinel-key" || loaded.Provider != ProviderGemini || loaded.Model != "gemini-4-hydrogen" {
		t.Fatalf("unexpected loaded config: %+v", loaded)
	}

	// clear
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	cfg, configured, _ = store.Load()
	if configured {
		t.Fatal("expected not configured after clear")
	}
}

func TestFileConfigStoreCorrupt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	store := NewFileConfigStore(path)

	if err := os.WriteFile(path, []byte("{not valid json"), 0600); err != nil {
		t.Fatal(err)
	}
	_, configured, err := store.Load()
	if err != nil {
		t.Fatalf("corrupt config should not error, got %v", err)
	}
	if configured {
		t.Fatal("corrupt config should be not configured")
	}

	// unknown version
	if err := os.WriteFile(path, []byte(`{"version":99,"config":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, configured, err = store.Load()
	if err != nil || configured {
		t.Fatalf("unknown version should be not configured, got configured=%v err=%v", configured, err)
	}

	// empty v1 config (valid JSON, version 1, but invalid config) => not configured
	if err := os.WriteFile(path, []byte(`{"version":1,"config":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, configured, err = store.Load()
	if err != nil || configured {
		t.Fatalf("empty v1 config should be not configured, got configured=%v err=%v", configured, err)
	}

	// invalid provider in v1 config => not configured
	if err := os.WriteFile(path, []byte(`{"version":1,"config":{"provider":"nope","apiKey":"k","model":"m"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, configured, err = store.Load()
	if err != nil || configured {
		t.Fatalf("invalid provider config should be not configured, got configured=%v err=%v", configured, err)
	}
}

func TestFileConfigStoreLegacyInnerVersionIgnored(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	store := NewFileConfigStore(path)

	// Legacy-shaped file: an extra "version" inside "config" (the removed field)
	// is an unknown JSON field and must be ignored; the envelope version is authoritative.
	legacy := fmt.Sprintf(`{"version":%d,"config":{"version":%d,"provider":"gemini","apiKey":"sentinel-key","model":"gemini-4-hydrogen"}}`, configFileVersion, configFileVersion)
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, configured, err := store.Load()
	if err != nil || !configured {
		t.Fatalf("expected legacy config to load, got configured=%v err=%v", configured, err)
	}
	if loaded.Provider != ProviderGemini || loaded.APIKey != "sentinel-key" || loaded.Model != "gemini-4-hydrogen" {
		t.Fatalf("unexpected loaded config: %+v", loaded)
	}
}

// TestFileConfigStoreSaveDirNotCreatable covers SPEC §4.1 R5 / AC-5: Save must
// return a wrapped error when the config file's parent cannot be created as a
// directory, leave the destination untouched, and leave no .tmp file behind.
func TestFileConfigStoreSaveDirNotCreatable(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocker, "agent.json")
	store := NewFileConfigStore(path)

	cfg := Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: "gemini-4-hydrogen"}
	err := store.Save(cfg)
	if err == nil {
		t.Fatal("expected Save to error when dir cannot be created")
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("expected wrapped error, got %v", err)
	}

	// Destination untouched.
	if _, err := os.Stat(path); err == nil {
		t.Fatal("destination should still not exist after failed Save")
	}

	// No .tmp file remains.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".agent-") {
			t.Fatalf("unexpected temp file leftover: %s", e.Name())
		}
	}
}

// TestFileConfigStoreSaveReadOnlyDir covers SPEC §4.1 R5 / AC-5: Save must
// return a wrapped error when the target directory is not writable, leave the
// destination untouched, and leave no .tmp file behind.
func TestFileConfigStoreSaveReadOnlyDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	store := NewFileConfigStore(path)

	cfg := Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: "gemini-4-hydrogen"}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.ReadFile(path)

	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)

	err := store.Save(cfg)
	if err == nil {
		t.Fatal("expected Save to error on read-only dir")
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("expected wrapped error, got %v", err)
	}

	// Destination untouched.
	got, _ := os.ReadFile(path)
	if string(got) != string(orig) {
		t.Fatal("destination was modified by failed Save")
	}

	// No .tmp file remains.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".agent-") {
			t.Fatalf("unexpected temp file leftover: %s", e.Name())
		}
	}
}

// TestFileConfigStoreSaveRenameFailure covers SPEC §4.1 R5 / AC-5: Save must
// return a wrapped error when os.Rename cannot replace the destination (e.g.
// the destination path is an existing directory), leave the destination
// untouched, and leave no .tmp file behind.
func TestFileConfigStoreSaveRenameFailure(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "dest")
	if err := os.Mkdir(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	store := NewFileConfigStore(dest)

	cfg := Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: "gemini-4-hydrogen"}
	err := store.Save(cfg)
	if err == nil {
		t.Fatal("expected Save to error when destination is a directory")
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("expected wrapped error, got %v", err)
	}

	// Destination untouched (still a directory).
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatal("destination was replaced by failed Save")
	}

	// No .tmp file remains.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".agent-") {
			t.Fatalf("unexpected temp file leftover: %s", e.Name())
		}
	}
}
