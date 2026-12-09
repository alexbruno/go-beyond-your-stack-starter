package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

// aiTimeout is the per-request AI timeout (SPEC §5/C5: 20 s).
const aiTimeout = 20 * time.Second

// Service orchestrates agent configuration and AI flows with deterministic
// fallback. It holds the config store and taxonomy; providers are built
// on-demand from the loaded config, or injected for testing.
//
// mu guards provider mutation (SetProvider) and the config read-modify-write
// sequence (SaveConfig/ClearConfig). It is never held while provider.Generate
// runs, so network I/O never blocks config reads or Status.
type Service struct {
	mu    sync.RWMutex
	store ConfigStore
	tax   *domain.Taxonomy
	// provider is the optional injected provider (tests). Read under mu in
	// getProvider; never dereferenced under mu.
	provider Provider
}

// NewService returns an agent Service.
func NewService(store ConfigStore, tax *domain.Taxonomy) *Service {
	return &Service{store: store, tax: tax}
}

// SetProvider injects a provider for testing, overriding config-based adapter
// construction.
func (s *Service) SetProvider(p Provider) {
	s.mu.Lock()
	s.provider = p
	s.mu.Unlock()
}

func (s *Service) getProvider(cfg Config) (Provider, error) {
	s.mu.RLock()
	provider := s.provider
	s.mu.RUnlock()
	if provider != nil {
		return provider, nil
	}
	return NewProvider(cfg)
}

// Status returns the safe status for the given input: provider/config metadata,
// current fingerprint, and provider catalogue. Never includes the API key.
func (s *Service) Status(input Input) (Status, error) {
	s.mu.RLock()
	cfg, configured, err := s.store.Load()
	if err != nil {
		// A store read error degrades to "not configured" rather than blocking.
		cfg, configured = Config{}, false
	}
	s.mu.RUnlock()

	providers := DefaultModels()
	sc := SafeConfig{}
	if configured {
		sc = SafeConfig{
			Configured: true,
			Provider:   cfg.Provider,
			Model:      cfg.Model,
			BaseURL:    cfg.BaseURL,
		}
	}
	return Status{
		SafeConfig:  sc,
		Fingerprint: Fingerprint(input.Profile, input.Path),
		Providers:   providers,
	}, nil
}

// SaveConfig validates and persists a config, applying the key-retention rule,
// then returns the safe status. An empty apiKey keeps the existing key when the
// provider is unchanged.
//
// The load -> ValidateConfig -> Save sequence is write-locked atomically. The
// lock is released before calling Status (RWMutex is not reentrant).
func (s *Service) SaveConfig(input Input, cfg Config) (Status, error) {
	s.mu.Lock()
	existing, configured, err := s.store.Load()
	if err != nil {
		existing, configured = Config{}, false
	}
	existingProvider := ProviderID("")
	existingKey := ""
	if configured {
		existingProvider = existing.Provider
		existingKey = existing.APIKey
	}

	// Validate and normalize: trim fields, apply default model, key retention,
	// and normalize Custom base URL.
	cfg, err = ValidateConfig(cfg, existingProvider, existingKey)
	if err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	if err := s.store.Save(cfg); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	s.mu.Unlock()
	return s.Status(input)
}

// ClearConfig removes the persisted config and returns the safe status.
//
// The clear is write-locked; the lock is released before calling Status.
func (s *Service) ClearConfig(input Input) (Status, error) {
	s.mu.Lock()
	if err := s.store.Clear(); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	s.mu.Unlock()
	return s.Status(input)
}

// invokeProvider is the single provider-invocation path for Plan/Suggest/Replan
// (AR-9). It loads config, resolves the provider, applies aiTimeout, and calls
// Generate. It returns (text, "") on success; otherwise ("", reason) where
// reason is a safe fallback reason.
func (s *Service) invokeProvider(ctx context.Context, system, user string, simulateFailure bool) (string, string) {
	if simulateFailure {
		return "", ReasonSimulated
	}

	s.mu.RLock()
	cfg, configured, err := s.store.Load()
	if err != nil {
		configured = false
	}
	s.mu.RUnlock()

	if !configured {
		return "", ReasonNoConfig
	}

	callCtx, cancel := context.WithTimeout(ctx, aiTimeout)
	defer cancel()

	provider, err := s.getProvider(cfg)
	if err != nil {
		return "", ReasonRequestFailed
	}

	text, genErr := provider.Generate(callCtx, system, user)
	if genErr != nil {
		return "", fallbackReason(genErr)
	}
	return text, ""
}

// Plan generates a personalized plan result, in AI or fallback mode.
// With no goal or empty path, no provider call is made.
func (s *Service) Plan(ctx context.Context, input Input, simulateFailure bool) (PlanResult, error) {
	fp := Fingerprint(input.Profile, input.Path)

	// No goal or empty path: deterministic fallback, no provider call.
	if input.Profile.Goal == nil || input.Path.State == domain.StateNoGoal || len(input.Path.Steps) == 0 {
		fb := FallbackPlan(input.Profile, input.Path)
		fb.Mode = "fallback"
		fb.Fingerprint = fp
		if simulateFailure {
			fb.FallbackReason = ReasonSimulated
		} else {
			fb.FallbackReason = ReasonNoPath
		}
		return fb, nil
	}

	text, reason := s.invokeProvider(ctx, systemInstruction, planUserPrompt(input.Profile, input.Path), simulateFailure)
	if reason == "" {
		if pr, ok := parsePlanResult(text, input, fp); ok {
			pr.Fingerprint = fp
			return pr, nil
		}
		reason = ReasonInvalidOutput
	}

	fb := FallbackPlan(input.Profile, input.Path)
	fb.Mode = "fallback"
	fb.FallbackReason = reason
	fb.Fingerprint = fp
	return fb, nil
}

// Suggest generates goal-to-skill suggestions, in AI or fallback mode.
func (s *Service) Suggest(ctx context.Context, input Input, goalType string, description string, simulateFailure bool) (SuggestionsResult, error) {
	text, reason := s.invokeProvider(ctx, systemInstruction, suggestUserPrompt(goalType, description, input.Profile, s.tax.Skills()), simulateFailure)
	if reason == "" {
		if sr, ok := parseSuggestionsResult(s.tax, text); ok {
			return sr, nil
		}
		reason = ReasonInvalidOutput
	}

	fb := FallbackSuggestions(s.tax, input.Profile, goalType, description)
	fb.Mode = "fallback"
	if reason != ReasonSimulated && len(fb.Suggestions) == 0 && fb.FallbackReason != "" {
		// Preserve ReasonNoTaxonomyMatch set by FallbackSuggestions, unless a
		// simulated failure takes precedence.
	} else {
		fb.FallbackReason = reason
	}
	return fb, nil
}

// Replan generates adaptive replanning commentary, in AI or fallback mode.
// With no goal or empty path, no provider call is made.
func (s *Service) Replan(ctx context.Context, input Input, simulateFailure bool) (ReplanResult, error) {
	if input.Profile.Goal == nil || input.Path.State == domain.StateNoGoal || len(input.Path.Steps) == 0 {
		fb := FallbackReplan(input.Profile, input.Path, input.Adaptation)
		fb.Mode = "fallback"
		if simulateFailure {
			fb.FallbackReason = ReasonSimulated
		} else {
			fb.FallbackReason = ReasonNoPath
		}
		return fb, nil
	}

	text, reason := s.invokeProvider(ctx, systemInstruction, replanUserPrompt(input.Profile, input.Path, input.Adaptation), simulateFailure)
	if reason == "" {
		if rr, ok := parseReplanResult(text); ok {
			return rr, nil
		}
		reason = ReasonInvalidOutput
	}

	fb := FallbackReplan(input.Profile, input.Path, input.Adaptation)
	fb.Mode = "fallback"
	fb.FallbackReason = reason
	return fb, nil
}

// fallbackReason maps a provider error to a secret-free fallback reason.
func fallbackReason(err error) string {
	if err == nil {
		return ReasonInvalidOutput
	}
	switch CategoryOf(err) {
	case ErrAuth:
		return ReasonAuth
	case ErrTimeout:
		return ReasonTimeout
	case ErrInvalidResp:
		return ReasonInvalidOutput
	case ErrRateLimit, ErrServer, ErrProvider:
		return ReasonRequestFailed
	default:
		return ReasonRequestFailed
	}
}

// parsePlanResult parses and strictly validates an AI plan payload. It returns
// ok=false when the output is invalid (missing fields, no valid steps for a
// non-empty path) so the caller falls back deterministically.
func parsePlanResult(text string, input Input, fp string) (PlanResult, bool) {
	clean := stripMarkdownFences(text)
	var payload PlanAIPayload
	if err := json.Unmarshal([]byte(clean), &payload); err != nil {
		return PlanResult{}, false
	}
	if strings.TrimSpace(payload.Summary) == "" ||
		strings.TrimSpace(payload.MiniProject) == "" ||
		strings.TrimSpace(payload.MasteryCheck) == "" ||
		strings.TrimSpace(payload.NextStepGuidance) == "" {
		return PlanResult{}, false
	}

	activeIDs := make(map[int]struct{}, len(input.Path.Steps))
	for _, st := range input.Path.Steps {
		activeIDs[st.Skill.ID] = struct{}{}
	}

	// Validate and dedupe AI steps; keep only active-path steps with complete
	// fields, in first-seen order.
	aiSteps := map[int]PlanStepAI{}
	order := []int{}
	seen := make(map[int]struct{})
	for _, s := range payload.Steps {
		if _, ok := activeIDs[s.SkillID]; !ok {
			continue
		}
		if _, dup := seen[s.SkillID]; dup {
			continue
		}
		if strings.TrimSpace(s.StudyFocus) == "" || strings.TrimSpace(s.Exercise) == "" || strings.TrimSpace(s.MasteryCheck) == "" {
			continue
		}
		seen[s.SkillID] = struct{}{}
		aiSteps[s.SkillID] = s
		order = append(order, s.SkillID)
	}

	if len(input.Path.Steps) > 0 && len(aiSteps) == 0 {
		return PlanResult{}, false
	}

	steps := make([]PlanStep, 0, len(input.Path.Steps))
	stepByID := make(map[int]domain.PathStep, len(input.Path.Steps))
	for _, st := range input.Path.Steps {
		stepByID[st.Skill.ID] = st
	}
	for _, st := range input.Path.Steps {
		if ai, ok := aiSteps[st.Skill.ID]; ok {
			steps = append(steps, PlanStep{
				Skill:        st.Skill,
				Path:         st.Path,
				StudyFocus:   ai.StudyFocus,
				Exercise:     ai.Exercise,
				MasteryCheck: ai.MasteryCheck,
			})
			continue
		}
		// Fill missing active steps with deterministic guidance, in path order.
		steps = append(steps, PlanStep{
			Skill:        st.Skill,
			Path:         st.Path,
			StudyFocus:   fallbackStudyFocus(st, stepByID, activeIDs),
			Exercise:     fallbackExercise(st, stepByID, activeIDs),
			MasteryCheck: fallbackMasteryCheck(st.Skill.Name),
		})
	}

	return PlanResult{
		Mode:             "ai",
		Fingerprint:      fp,
		Summary:          payload.Summary,
		Steps:            steps,
		MiniProject:      payload.MiniProject,
		MasteryCheck:     payload.MasteryCheck,
		NextStepGuidance: payload.NextStepGuidance,
	}, true
}

// parseSuggestionsResult parses and validates an AI suggestions payload. IDs
// must exist in the taxonomy; unknown IDs are filtered, duplicates removed,
// rationale trimmed non-empty, capped at 8. Returns ok=false if none remain.
func parseSuggestionsResult(tax *domain.Taxonomy, text string) (SuggestionsResult, bool) {
	clean := stripMarkdownFences(text)
	var payload SuggestionsAIPayload
	if err := json.Unmarshal([]byte(clean), &payload); err != nil {
		return SuggestionsResult{}, false
	}

	seen := make(map[int]struct{})
	suggestions := []Suggestion{}
	for _, s := range payload.Suggestions {
		if _, ok := seen[s.SkillID]; ok {
			continue
		}
		if strings.TrimSpace(s.Rationale) == "" {
			continue
		}
		domainSkill := tax.SkillByID(s.SkillID)
		if domainSkill == nil {
			continue
		}
		if len(suggestions) >= 8 {
			break
		}
		seen[s.SkillID] = struct{}{}
		suggestions = append(suggestions, Suggestion{
			Skill:     *domainSkill,
			Path:      skillPath(tax, domainSkill.ID),
			Rationale: strings.TrimSpace(s.Rationale),
		})
	}
	if len(suggestions) == 0 {
		return SuggestionsResult{}, false
	}
	return SuggestionsResult{
		Mode:        "ai",
		Suggestions: suggestions,
	}, true
}

// parseReplanResult parses and validates an AI replan payload. All three
// fields must be non-empty after trim; otherwise ok=false.
func parseReplanResult(text string) (ReplanResult, bool) {
	clean := stripMarkdownFences(text)
	var payload ReplanAIPayload
	if err := json.Unmarshal([]byte(clean), &payload); err != nil {
		return ReplanResult{}, false
	}
	if strings.TrimSpace(payload.Summary) == "" ||
		strings.TrimSpace(payload.Impact) == "" ||
		strings.TrimSpace(payload.NextFocus) == "" {
		return ReplanResult{}, false
	}
	return ReplanResult{
		Mode:      "ai",
		Summary:   payload.Summary,
		Impact:    payload.Impact,
		NextFocus: payload.NextFocus,
	}, true
}
