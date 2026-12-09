package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/agent"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/service"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/storage"
)

func newAgentTestSuite(t *testing.T) (*service.Service, *domain.Taxonomy, *agent.Service) {
	t.Helper()
	dir := t.TempDir()
	taxPath := filepath.Join(dir, "skills.json")
	data := `[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33},
		{"id": 52, "name": "Golang", "parent_id": null},
		{"id": 13, "name": "Docker", "parent_id": null}
	]`
	if err := os.WriteFile(taxPath, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	tax, err := domain.LoadTaxonomy(taxPath)
	if err != nil {
		t.Fatal(err)
	}
	store := storage.NewFileStore(filepath.Join(t.TempDir(), "state.json"))
	svc, err := service.NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	agentSvc := agent.NewService(agent.NewFileConfigStore(filepath.Join(t.TempDir(), "agent.json")), tax)
	return svc, tax, agentSvc
}

func TestAgentStatusNoConfig(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	w := exec(mux, "GET", "/api/agent/status", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if b["configured"] != false {
		t.Fatalf("expected not configured, got %v", b)
	}
	if b["provider"] != nil {
		t.Fatalf("expected no provider, got %v", b["provider"])
	}
	bodyStr := w.Body.String()
	if strings.Contains(bodyStr, "sentinel") || strings.Contains(bodyStr, "apiKey") {
		t.Fatalf("secret leaked in status: %s", bodyStr)
	}
}

func TestAgentConfigSaveAndStatus(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)

	// Save gemini config (model defaults).
	w := exec(mux, "PUT", "/api/agent/config", map[string]any{"provider": "gemini", "apiKey": "sentinel-key"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if b["configured"] != true || b["provider"] != "gemini" || b["model"] != "gemini-4-hydrogen" {
		t.Fatalf("unexpected config status: %v", b)
	}
	if strings.Contains(w.Body.String(), "sentinel-key") {
		t.Fatalf("key leaked in config response: %s", w.Body.String())
	}

	// Status reflects config.
	w = exec(mux, "GET", "/api/agent/status", nil)
	b = bodyOf(t, w)
	if b["configured"] != true || b["model"] != "gemini-4-hydrogen" {
		t.Fatalf("unexpected status: %v", b)
	}

	// Empty key keeps existing key for same provider.
	w = exec(mux, "PUT", "/api/agent/config", map[string]any{"provider": "gemini", "apiKey": ""})
	if w.Code != 200 {
		t.Fatalf("expected 200 key retention, got %d", w.Code)
	}
	b = bodyOf(t, w)
	if b["configured"] != true {
		t.Fatalf("expected still configured after key retention, got %v", b)
	}
}

func TestAgentConfigValidation(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)

	cases := []struct {
		name string
		body map[string]any
		code string
	}{
		{"invalid provider", map[string]any{"provider": "nope", "apiKey": "k", "model": "m"}, "invalid_provider"},
		{"missing api key", map[string]any{"provider": "gemini", "apiKey": ""}, "missing_api_key"},
		{"custom missing base url", map[string]any{"provider": "custom", "apiKey": "k", "model": "m"}, "invalid_base_url"},
		{"custom userinfo base url", map[string]any{"provider": "custom", "apiKey": "k", "model": "m", "baseUrl": "https://user@example.com"}, "invalid_base_url"},
		{"built-in rejects base url", map[string]any{"provider": "gemini", "apiKey": "k", "model": "m", "baseUrl": "https://example.com"}, "invalid_base_url"},
		{"custom missing model", map[string]any{"provider": "custom", "apiKey": "k", "baseUrl": "https://example.com"}, "invalid_model"},
		{"empty key different provider", map[string]any{"provider": "openai", "apiKey": ""}, "missing_api_key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := exec(mux, "PUT", "/api/agent/config", tc.body)
			if w.Code != 400 || codeOf(t, w) != tc.code {
				t.Fatalf("expected 400 %s, got %d %s", tc.code, w.Code, codeOf(t, w))
			}
		})
	}
}

func TestAgentConfigClear(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	exec(mux, "PUT", "/api/agent/config", map[string]any{"provider": "gemini", "apiKey": "k", "model": "m"})
	w := exec(mux, "DELETE", "/api/agent/config", nil)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	b := bodyOf(t, w)
	if b["configured"] != false {
		t.Fatalf("expected not configured after clear, got %v", b)
	}
}

func TestAgentConfigTrimAndNormalize(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)

	// Padded key/model/baseUrl should be trimmed and normalized on save.
	w := exec(mux, "PUT", "/api/agent/config", map[string]any{
		"provider": "  custom  ",
		"apiKey":   "  sentinel-key  ",
		"model":    "  mock-model  ",
		"baseUrl":  "  http://127.0.0.1:18090/v1/  ",
	})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if b["configured"] != true || b["provider"] != "custom" || b["model"] != "mock-model" {
		t.Fatalf("unexpected trimmed status: %v", b)
	}
	baseURL, _ := b["baseUrl"].(string)
	if baseURL != "http://127.0.0.1:18090/v1" {
		t.Fatalf("expected normalized baseUrl, got %q", baseURL)
	}
	if strings.Contains(w.Body.String(), "sentinel-key") {
		t.Fatalf("key leaked in config response: %s", w.Body.String())
	}
}

func TestAgentPlanFallbackNoConfig(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	// Set a spec profile so there's a path.
	setSpecProfile(t, mux)

	w := exec(mux, "POST", "/api/agent/plan", map[string]any{})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	b := bodyOf(t, w)
	if b["mode"] != "fallback" || b["fallbackReason"] != "No AI provider configured" {
		t.Fatalf("expected no-config fallback, got %v", b)
	}
	if strings.Contains(w.Body.String(), "sentinel") {
		t.Fatalf("secret leaked in plan: %s", w.Body.String())
	}
}

func TestAgentPlanSimulated(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	setSpecProfile(t, mux)
	w := exec(mux, "POST", "/api/agent/plan", map[string]any{"simulateFailure": true})
	b := bodyOf(t, w)
	if b["mode"] != "fallback" || b["fallbackReason"] != "Simulated failure — showing deterministic guidance" {
		t.Fatalf("expected simulated fallback, got %v", b)
	}
}

func TestAgentSuggestFallbackNoTaxonomyMatch(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	setSpecProfile(t, mux)
	w := exec(mux, "POST", "/api/agent/suggest-skills", map[string]any{"goalType": "role", "description": "quantum physics nonsense zyxw"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	b := bodyOf(t, w)
	// 007: a no-match description preserves ReasonNoTaxonomyMatch.
	if b["mode"] != "fallback" || b["fallbackReason"] != "No taxonomy skill matched the goal description" {
		t.Fatalf("expected no-taxonomy-match fallback, got %v", b)
	}
	suggs, _ := b["suggestions"].([]any)
	if len(suggs) != 0 {
		t.Fatalf("expected empty suggestions, got %d", len(suggs))
	}
}

func TestAgentSuggestFallbackNoConfig(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	setSpecProfile(t, mux)
	w := exec(mux, "POST", "/api/agent/suggest-skills", map[string]any{"goalType": "role", "description": "golang"})
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	b := bodyOf(t, w)
	// 007: when the fallback finds suggestions, the AI failure reason
	// (ReasonNoConfig) is used instead of the taxonomy reason.
	if b["mode"] != "fallback" || b["fallbackReason"] != "No AI provider configured" {
		t.Fatalf("expected no-config fallback, got %v", b)
	}
	suggs, _ := b["suggestions"].([]any)
	if len(suggs) == 0 {
		t.Fatalf("expected suggestions for 'golang', got none")
	}
}

func TestAgentReplanFallbackNoConfig(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	setSpecProfile(t, mux)
	w := exec(mux, "POST", "/api/agent/replan", map[string]any{})
	b := bodyOf(t, w)
	if b["mode"] != "fallback" || b["fallbackReason"] != "No AI provider configured" {
		t.Fatalf("expected no-config fallback, got %v", b)
	}
}

func TestAgentReplanWithAdaptation(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	setSpecProfile(t, mux)

	// Replan with adaptation counts + simulateFailure -> fallback impact includes counts.
	w := exec(mux, "POST", "/api/agent/replan", map[string]any{
		"simulateFailure": true,
		"adaptation":      map[string]any{"added": 2, "removed": 1, "keptCompleted": 1, "archivedCompleted": 1},
	})
	b := bodyOf(t, w)
	if b["mode"] != "fallback" || b["fallbackReason"] != "Simulated failure — showing deterministic guidance" {
		t.Fatalf("expected simulated fallback, got %v", b)
	}
	impact, ok := b["impact"].(string)
	if !ok {
		t.Fatalf("expected impact string, got %v", b["impact"])
	}
	if !strings.Contains(impact, "2 added") || !strings.Contains(impact, "1 removed") ||
		!strings.Contains(impact, "1 completed kept") || !strings.Contains(impact, "1 archived") {
		t.Fatalf("expected impact to include adaptation counts, got %q", impact)
	}
}

func TestAgentSuggestValidation(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	w := exec(mux, "POST", "/api/agent/suggest-skills", map[string]any{"goalType": "boss", "description": "x"})
	if w.Code != 400 || codeOf(t, w) != "invalid_goal_type" {
		t.Fatalf("expected invalid_goal_type, got %d %s", w.Code, codeOf(t, w))
	}
	w = exec(mux, "POST", "/api/agent/suggest-skills", map[string]any{"goalType": "role", "description": "   "})
	if w.Code != 400 || codeOf(t, w) != "invalid_goal_description" {
		t.Fatalf("expected invalid_goal_description, got %d %s", w.Code, codeOf(t, w))
	}
}

func TestAgentPlanAIMockCustomProvider(t *testing.T) {
	svc, tax, agentSvc := newAgentTestSuite(t)
	mux := New(svc, tax, agentSvc)
	setSpecProfile(t, mux)

	// Mock provider server returns an OpenAI-compatible response whose
	// content is the plan JSON schema.
	planContent := `{"summary":"mock summary","steps":[{"skillId":33,"studyFocus":"focus Node","exercise":"ex Node","masteryCheck":"check Node"},{"skillId":113,"studyFocus":"focus Next","exercise":"ex Next","masteryCheck":"check Next"}],"miniProject":"mock mini project","masteryCheck":"mock mastery","nextStepGuidance":"mock next guidance"}`
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sentinel-key" {
			t.Errorf("unexpected authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		outer := map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": planContent}}}}
		b, _ := json.Marshal(outer)
		_, _ = w.Write(b)
	}))
	defer mock.Close()

	// Configure custom provider against mock.
	w := exec(mux, "PUT", "/api/agent/config", map[string]any{
		"provider": "custom", "apiKey": "sentinel-key", "model": "mock-model", "baseUrl": mock.URL,
	})
	if w.Code != 200 {
		t.Fatalf("expected 200 config, got %d body=%s", w.Code, w.Body.String())
	}

	// Plan -> AI mode.
	wp := exec(mux, "POST", "/api/agent/plan", map[string]any{})
	if wp.Code != 200 {
		t.Fatalf("expected 200 plan, got %d body=%s", wp.Code, wp.Body.String())
	}
	bp := bodyOf(t, wp)
	if bp["mode"] != "ai" {
		t.Fatalf("expected ai mode, got %v", bp)
	}
	if bp["summary"] != "mock summary" {
		t.Fatalf("expected plan from mock, got %v", bp)
	}
	if len(bp["steps"].([]any)) != 2 {
		t.Fatalf("expected 2 steps, got %v", bp["steps"])
	}
	if strings.Contains(wp.Body.String(), "sentinel-key") {
		t.Fatalf("key leaked in AI plan response: %s", wp.Body.String())
	}

	// Suggest -> AI mode.
	mock2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		suggContent := `{"suggestions":[{"skillId":52,"rationale":"Go fits"}]}`
		outer := map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": suggContent}}}}
		b, _ := json.Marshal(outer)
		_, _ = w.Write(b)
	}))
	defer mock2.Close()
	exec(mux, "PUT", "/api/agent/config", map[string]any{
		"provider": "custom", "apiKey": "sentinel-key", "model": "mock-model", "baseUrl": mock2.URL,
	})
	ws := exec(mux, "POST", "/api/agent/suggest-skills", map[string]any{"goalType": "role", "description": "Go backend"})
	bs := bodyOf(t, ws)
	if bs["mode"] != "ai" {
		t.Fatalf("expected ai suggestions, got %v", bs)
	}
}
