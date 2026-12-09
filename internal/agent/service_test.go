package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

type fakeProvider struct {
	mu        sync.Mutex
	text      string
	err       error
	callCount int
	failAfter int // fails this many calls then succeeds
}

func (f *fakeProvider) Generate(ctx context.Context, system, user string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.callCount++
	if f.failAfter > 0 && f.callCount <= f.failAfter {
		f.failAfter--
		return "", errors.New("boom")
	}
	return f.text, f.err
}

func (f *fakeProvider) set(text string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.text = text
	f.err = err
}

type fakeStore struct {
	mu  sync.Mutex
	cfg Config
	set bool
	err error
}

func (f *fakeStore) Load() (Config, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return Config{}, false, f.err
	}
	return f.cfg, f.set, nil
}

func (f *fakeStore) Save(cfg Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.cfg = cfg
	f.set = true
	return nil
}

func (f *fakeStore) Clear() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.cfg = Config{}
	f.set = false
	return nil
}

func mustTax(t *testing.T) *domain.Taxonomy {
	t.Helper()
	data := `[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33},
		{"id": 52, "name": "Golang", "parent_id": null},
		{"id": 13, "name": "Docker", "parent_id": null}
	]`
	dir := t.TempDir()
	path := filepath.Join(dir, "skills.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	tax, err := domain.LoadTaxonomy(path)
	if err != nil {
		t.Fatalf("tax: %v", err)
	}
	return tax
}

func specProfile() domain.Profile {
	return domain.Profile{
		Skills: []domain.ProfileSkill{
			{SkillID: 7, Level: domain.Advanced, Years: 5, Note: ""},
		},
		Goal:         &domain.Goal{Type: domain.RoleType, Description: "Next.js", TargetSkills: []int{113}},
		GapOverrides: domain.GapOverrides{Added: []int{}, Removed: []int{}},
		Progress:     map[int]domain.StepProgress{},
	}
}

func specPath() domain.PathView {
	seven := 7
	return domain.PathView{
		State: domain.StateInProgress,
		Steps: []domain.PathStep{
			{Skill: domain.Skill{ID: 33, Name: "Node.js", ParentID: &seven}, Path: []string{"JavaScript", "Node.js"}, Role: domain.RolePrerequisite, StudyFocus: domain.FocusBuild},
			{Skill: domain.Skill{ID: 113, Name: "Next.js", ParentID: &seven}, Path: []string{"JavaScript", "Node.js", "Next.js"}, Role: domain.RoleTarget, StudyFocus: domain.FocusFoundation},
		},
		CompletedCount: 0,
		TotalCount:     2,
		Percent:        0,
		NextStepID:     &[]int{33}[0],
	}
}

func TestAgentPlanAISuccess(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: "gemini-4-hydrogen"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`{"summary":"AI plan summary.","steps":[{"skillId":33,"studyFocus":"focus Node","exercise":"ex Node","masteryCheck":"check Node"},{"skillId":113,"studyFocus":"focus Next","exercise":"ex Next","masteryCheck":"check Next"}],"miniProject":"AI mini project","masteryCheck":"AI mastery","nextStepGuidance":"AI next guidance"}`, nil)
	svc.SetProvider(fp)

	res, err := svc.Plan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "ai" {
		t.Fatalf("expected mode ai, got %s", res.Mode)
	}
	if res.FallbackReason != "" {
		t.Fatalf("expected no fallback reason, got %s", res.FallbackReason)
	}
	if res.Summary != "AI plan summary." {
		t.Fatalf("unexpected summary: %s", res.Summary)
	}
	if len(res.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(res.Steps))
	}
	if res.Steps[0].Skill.ID != 33 || res.Steps[1].Skill.ID != 113 {
		t.Fatalf("unexpected step order: %v", res.Steps)
	}
	if res.MiniProject != "AI mini project" || res.NextStepGuidance != "AI next guidance" {
		t.Fatalf("unexpected fields: %q %q", res.MiniProject, res.NextStepGuidance)
	}
	if fp.callCount != 1 {
		t.Fatalf("expected 1 provider call, got %d", fp.callCount)
	}
}

func TestAgentPlanNoConfigFallback(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{} // not configured
	svc := NewService(store, tax)
	res, err := svc.Plan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" {
		t.Fatalf("expected fallback, got %s", res.Mode)
	}
	if res.FallbackReason != ReasonNoConfig {
		t.Fatalf("expected no-config reason, got %s", res.FallbackReason)
	}
	if len(res.Steps) != 2 {
		t.Fatalf("expected fallback to cover 2 steps, got %d", len(res.Steps))
	}
}

func TestAgentPlanSimulatedFallback(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	svc.SetProvider(fp)
	res, err := svc.Plan(context.Background(), input, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonSimulated {
		t.Fatalf("expected simulated fallback, got %s/%s", res.Mode, res.FallbackReason)
	}
	if fp.callCount != 0 {
		t.Fatalf("expected no provider call on simulate, got %d", fp.callCount)
	}
}

func TestAgentPlanInvalidOutputFallback(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`not json`, nil)
	svc.SetProvider(fp)
	res, err := svc.Plan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonInvalidOutput {
		t.Fatalf("expected invalid-output fallback, got %s/%s", res.Mode, res.FallbackReason)
	}
}

func TestAgentPlanNoGoalFallback(t *testing.T) {
	tax := mustTax(t)
	prof := domain.Profile{Skills: []domain.ProfileSkill{}, Goal: nil, GapOverrides: domain.GapOverrides{}, Progress: map[int]domain.StepProgress{}}
	path := domain.PathView{State: domain.StateNoGoal}
	input := Input{Profile: prof, Path: path}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	svc.SetProvider(fp)
	res, err := svc.Plan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonNoPath {
		t.Fatalf("expected no-path fallback, got %s/%s", res.Mode, res.FallbackReason)
	}
	if fp.callCount != 0 {
		t.Fatalf("expected no provider call for no-goal, got %d", fp.callCount)
	}
}

func TestAgentPlanMergeFillsMissing(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`{"summary":"s.","steps":[{"skillId":33,"studyFocus":"f","exercise":"e","masteryCheck":"c"}],"miniProject":"mp","masteryCheck":"mc","nextStepGuidance":"ng"}`, nil)
	svc.SetProvider(fp)
	res, err := svc.Plan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "ai" {
		t.Fatalf("expected ai, got %s", res.Mode)
	}
	if len(res.Steps) != 2 {
		t.Fatalf("expected all 2 steps covered, got %d", len(res.Steps))
	}
	if res.Steps[0].Skill.ID != 33 || res.Steps[1].Skill.ID != 113 {
		t.Fatalf("unexpected step ids: %v %v", res.Steps[0].Skill.ID, res.Steps[1].Skill.ID)
	}
	if res.Steps[0].StudyFocus != "f" {
		t.Fatalf("expected AI study focus, got %s", res.Steps[0].StudyFocus)
	}
	if res.Steps[1].StudyFocus == "f" {
		t.Fatal("expected deterministic fill for missing step")
	}
}

func TestAgentPlanNoValidStepsFallback(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`{"summary":"s.","steps":[{"skillId":999,"studyFocus":"f","exercise":"e","masteryCheck":"c"}],"miniProject":"mp","masteryCheck":"mc","nextStepGuidance":"ng"}`, nil)
	svc.SetProvider(fp)
	res, err := svc.Plan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonInvalidOutput {
		t.Fatalf("expected invalid-output fallback, got %s/%s", res.Mode, res.FallbackReason)
	}
}

func TestAgentSuggestionsAI(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	store := &fakeStore{cfg: Config{Provider: ProviderOpenAI, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`{"suggestions":[{"skillId":52,"rationale":"Go fits the goal"},{"skillId":13,"rationale":"Docker fits"}]}`, nil)
	svc.SetProvider(fp)
	res, err := svc.Suggest(context.Background(), input, "role", "Go backend", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "ai" {
		t.Fatalf("expected ai, got %s", res.Mode)
	}
	if len(res.Suggestions) != 2 {
		t.Fatalf("expected 2 suggestions, got %d", len(res.Suggestions))
	}
}

func TestAgentSuggestionsFilterDedupeCap(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	store := &fakeStore{cfg: Config{Provider: ProviderOpenAI, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`{"suggestions":[{"skillId":999,"rationale":"x"},{"skillId":52,"rationale":"a"},{"skillId":52,"rationale":"b"},{"skillId":13,"rationale":"c"}]}`, nil)
	svc.SetProvider(fp)
	res, err := svc.Suggest(context.Background(), input, "role", "x", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "ai" {
		t.Fatalf("expected ai, got %s", res.Mode)
	}
	if len(res.Suggestions) != 2 {
		t.Fatalf("expected 2 after filter/dedupe, got %d", len(res.Suggestions))
	}
	for _, s := range res.Suggestions {
		if s.Skill.ID == 999 {
			t.Fatal("unknown skill should be filtered")
		}
	}
}

func TestAgentSuggestionsNoMatchFallback(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	store := &fakeStore{cfg: Config{Provider: ProviderOpenAI, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`{"suggestions":[{"skillId":999,"rationale":"x"}]}`, nil)
	svc.SetProvider(fp)
	res, err := svc.Suggest(context.Background(), input, "role", "x", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonNoTaxonomyMatch {
		t.Fatalf("expected no-taxonomy-match fallback preserved, got %s/%s", res.Mode, res.FallbackReason)
	}
}

func TestAgentSuggestionsDeterministicFallbackNoMatch(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	store := &fakeStore{} // not configured
	svc := NewService(store, tax)
	res, err := svc.Suggest(context.Background(), input, "role", "quantum physics nonsense", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonNoTaxonomyMatch {
		t.Fatalf("expected no-taxonomy-match fallback preserved, got %s/%s", res.Mode, res.FallbackReason)
	}
	if len(res.Suggestions) != 0 {
		t.Fatalf("expected empty suggestions on no match, got %d", len(res.Suggestions))
	}
}

func TestAgentReplanAI(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath(), Adaptation: &AdaptationSummary{Added: 1, Removed: 0, KeptCompleted: 0, ArchivedCompleted: 0}}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`{"summary":"AI summary","impact":"AI impact","nextFocus":"AI focus"}`, nil)
	svc.SetProvider(fp)
	res, err := svc.Replan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "ai" || res.Summary != "AI summary" || res.Impact != "AI impact" || res.NextFocus != "AI focus" {
		t.Fatalf("unexpected replan result: %+v", res)
	}
}

func TestAgentReplanInvalidOutputFallback(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	fp.set(`{"summary":"only summary"}`, nil)
	svc.SetProvider(fp)
	res, err := svc.Replan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonInvalidOutput {
		t.Fatalf("expected invalid-output fallback, got %s/%s", res.Mode, res.FallbackReason)
	}
}

func TestAgentReplanNoPathFallback(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: domain.PathView{State: domain.StateNoGoal}}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	fp := &fakeProvider{}
	svc.SetProvider(fp)
	res, err := svc.Replan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonNoPath {
		t.Fatalf("expected no-path fallback, got %s/%s", res.Mode, res.FallbackReason)
	}
}

func TestAgentReplanFallbackWithAdaptation(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath(), Adaptation: &AdaptationSummary{Added: 2, Removed: 1, KeptCompleted: 1, ArchivedCompleted: 1}}
	store := &fakeStore{} // not configured
	svc := NewService(store, tax)
	res, err := svc.Replan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Mode != "fallback" || res.FallbackReason != ReasonNoConfig {
		t.Fatalf("expected no-config fallback, got %s/%s", res.Mode, res.FallbackReason)
	}
	if res.Impact != "2 added, 1 removed, 1 completed kept, 1 archived (progress preserved)." {
		t.Fatalf("unexpected impact: %s", res.Impact)
	}
}

func TestFingerprintStableAndChanging(t *testing.T) {
	prof := specProfile()
	path := specPath()
	fp1 := Fingerprint(prof, path)
	fp2 := Fingerprint(prof, path)
	if fp1 != fp2 {
		t.Fatalf("fingerprint not stable: %s vs %s", fp1, fp2)
	}
	if fp1 == "" {
		t.Fatal("empty fingerprint")
	}
	prof2 := specProfile()
	prof2.Goal.Description = "Changed description"
	fp3 := Fingerprint(prof2, path)
	if fp3 == fp1 {
		t.Fatal("fingerprint should change on goal change")
	}
}

func TestStatusNoKey(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{cfg: Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: "m"}, set: true}
	svc := NewService(store, tax)
	status, err := svc.Status(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Configured || status.Provider != ProviderGemini || status.Model != "m" {
		t.Fatalf("unexpected status: %+v", status.SafeConfig)
	}
	if len(status.Providers) != 4 {
		t.Fatalf("expected 4 providers, got %d", len(status.Providers))
	}
}

func TestSaveAndClearConfig(t *testing.T) {
	tax := mustTax(t)
	input := Input{Profile: specProfile(), Path: specPath()}
	store := &fakeStore{}
	svc := NewService(store, tax)

	status, err := svc.SaveConfig(input, Config{Provider: ProviderGemini, APIKey: "sentinel-key", Model: ""})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Configured || status.Model != "gemini-4-hydrogen" {
		t.Fatalf("unexpected status after save: %+v", status.SafeConfig)
	}

	// Empty key keeps existing for same provider.
	status, err = svc.SaveConfig(input, Config{Provider: ProviderGemini, APIKey: "", Model: ""})
	if err != nil || !status.Configured {
		t.Fatalf("expected key retention, got %+v err=%v", status.SafeConfig, err)
	}

	// Empty key for different provider => missing_api_key.
	_, err = svc.SaveConfig(input, Config{Provider: ProviderOpenAI, APIKey: "", Model: "m"})
	if err == nil {
		t.Fatal("expected missing_api_key error for different provider empty key")
	}

	// Clear.
	status, err = svc.ClearConfig(input)
	if err != nil || status.Configured {
		t.Fatalf("expected not configured after clear, got %+v", status.SafeConfig)
	}
}

func TestFallbackSuggestionsTokenMatch(t *testing.T) {
	tax := mustTax(t)
	prof := specProfile()
	res := FallbackSuggestions(tax, prof, "role", "Go backend")
	if res.FallbackReason != "" {
		t.Fatalf("expected no reason, got %s", res.FallbackReason)
	}
	ids := []int{}
	for _, s := range res.Suggestions {
		ids = append(ids, s.Skill.ID)
	}
	// "Go" should match Golang(52) exactly; "backend" matches nothing.
	found52 := false
	for _, id := range ids {
		if id == 52 {
			found52 = true
		}
	}
	if !found52 {
		t.Fatalf("expected Golang(52) suggestion, got %v", ids)
	}
	if len(res.Suggestions) > 5 {
		t.Fatalf("expected cap 5, got %d", len(res.Suggestions))
	}
}

// TestFallbackSuggestionsSumScores asserts multi-token names (e.g. "Next.js")
// rank above single-token matches when scores are summed across tokens.
func TestFallbackSuggestionsSumScores(t *testing.T) {
	tax := mustTax(t)
	prof := specProfile()
	// JavaScript(7) is owned; Node.js(33) and Next.js(113) are not.
	res := FallbackSuggestions(tax, prof, "role", "Next.js")
	if res.FallbackReason != "" {
		t.Fatalf("expected no reason, got %s", res.FallbackReason)
	}
	if len(res.Suggestions) == 0 {
		t.Fatal("expected at least one suggestion")
	}
	if res.Suggestions[0].Skill.ID != 113 {
		t.Fatalf("expected Next.js(113) first, got %v", res.Suggestions[0].Skill.ID)
	}
}

func TestFallbackSuggestionsNoMatch(t *testing.T) {
	tax := mustTax(t)
	prof := specProfile()
	res := FallbackSuggestions(tax, prof, "role", "quantum physics nonsense zyxw")
	if res.FallbackReason != ReasonNoTaxonomyMatch {
		t.Fatalf("expected no-match reason, got %s", res.FallbackReason)
	}
	if len(res.Suggestions) != 0 {
		t.Fatalf("expected empty suggestions, got %d", len(res.Suggestions))
	}
}

func TestFallbackPlanAndReplan(t *testing.T) {
	prof := specProfile()
	path := specPath()
	fb := FallbackPlan(prof, path)
	if len(fb.Steps) != 2 || fb.Summary == "" || fb.MiniProject == "" || fb.NextStepGuidance == "" {
		t.Fatalf("unexpected fallback plan: %+v", fb)
	}
	fbr := FallbackReplan(prof, path, &AdaptationSummary{Added: 1, Removed: 1, KeptCompleted: 0, ArchivedCompleted: 0})
	if fbr.Summary == "" || fbr.Impact == "" || fbr.NextFocus == "" {
		t.Fatalf("unexpected fallback replan: %+v", fbr)
	}
}

func suggestSvc(t *testing.T, configured bool, p Provider) *Service {
	t.Helper()
	tax := mustTax(t)
	cfg := Config{Provider: ProviderGemini, APIKey: "k", Model: "m"}
	store := &fakeStore{cfg: cfg, set: configured}
	svc := NewService(store, tax)
	if p != nil {
		svc.SetProvider(p)
	}
	return svc
}

// TestAgentSuggestNoConfig: no configured provider → ReasonNoConfig.
func TestAgentSuggestNoConfig(t *testing.T) {
	svc := suggestSvc(t, false, nil)
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	res, err := svc.Suggest(context.Background(), input, "role", "Go backend", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonNoConfig {
		t.Fatalf("expected ReasonNoConfig, got %s", res.FallbackReason)
	}
}

// TestAgentSuggestProviderConstructionFailure: getProvider error → ReasonRequestFailed.
func TestAgentSuggestProviderConstructionFailure(t *testing.T) {
	tax := mustTax(t)
	store := &fakeStore{cfg: Config{Provider: ProviderID("bogus"), APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax) // no injected provider → NewProvider is used
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	res, err := svc.Suggest(context.Background(), input, "role", "Go backend", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonRequestFailed {
		t.Fatalf("expected ReasonRequestFailed, got %s", res.FallbackReason)
	}
}

// TestAgentSuggestGenerateAuthFailure: Generate auth error → ReasonAuth.
func TestAgentSuggestGenerateAuthFailure(t *testing.T) {
	svc := suggestSvc(t, true, &fakeProvider{err: ProviderError{Category: ErrAuth, Message: "auth failed"}})
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	res, err := svc.Suggest(context.Background(), input, "role", "Go backend", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonAuth {
		t.Fatalf("expected ReasonAuth, got %s", res.FallbackReason)
	}
}

// TestAgentSuggestGenerateTimeoutFailure: Generate timeout → ReasonTimeout.
func TestAgentSuggestGenerateTimeoutFailure(t *testing.T) {
	svc := suggestSvc(t, true, &fakeProvider{err: ProviderError{Category: ErrTimeout, Message: "timed out"}})
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	res, err := svc.Suggest(context.Background(), input, "role", "Go backend", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonTimeout {
		t.Fatalf("expected ReasonTimeout, got %s", res.FallbackReason)
	}
}

// TestAgentSuggestGenerateRequestFailure: Generate provider error → ReasonRequestFailed.
func TestAgentSuggestGenerateRequestFailure(t *testing.T) {
	svc := suggestSvc(t, true, &fakeProvider{err: ProviderError{Category: ErrProvider, Message: "boom"}})
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	res, err := svc.Suggest(context.Background(), input, "role", "Go backend", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonRequestFailed {
		t.Fatalf("expected ReasonRequestFailed, got %s", res.FallbackReason)
	}
}

// TestAgentSuggestInvalidOutput: parse failure → ReasonInvalidOutput.
func TestAgentSuggestInvalidOutput(t *testing.T) {
	svc := suggestSvc(t, true, &fakeProvider{text: "not json", err: nil})
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	res, err := svc.Suggest(context.Background(), input, "role", "Go backend", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonInvalidOutput {
		t.Fatalf("expected ReasonInvalidOutput, got %s", res.FallbackReason)
	}
}

// TestAgentSuggestSimulatedNoMatch asserts ReasonSimulated always wins over a
// taxonomy no-match (007): simulating LLM failure must not surface the taxonomy
// reason when the description matches no skill.
func TestAgentSuggestSimulatedNoMatch(t *testing.T) {
	svc := suggestSvc(t, true, &fakeProvider{})
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	res, err := svc.Suggest(context.Background(), input, "role", "quantum physics nonsense zyxw", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonSimulated {
		t.Fatalf("expected ReasonSimulated, got %s", res.FallbackReason)
	}
	if len(res.Suggestions) != 0 {
		t.Fatalf("expected empty suggestions, got %d", len(res.Suggestions))
	}
}

// TestAgentSuggestNoTaxonomyMatchPreserved: invokeProvider failure reason is
// dropped when FallbackSuggestions reports ReasonNoTaxonomyMatch with no
// suggestions (007).
func TestAgentSuggestNoTaxonomyMatchPreserved(t *testing.T) {
	svc := suggestSvc(t, true, &fakeProvider{text: `{"suggestions":[{"skillId":999,"rationale":"x"}]}`, err: nil})
	input := Input{Profile: specProfile(), Path: domain.PathView{}}
	res, err := svc.Suggest(context.Background(), input, "role", "x", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonNoTaxonomyMatch {
		t.Fatalf("expected ReasonNoTaxonomyMatch preserved, got %s", res.FallbackReason)
	}
	if len(res.Suggestions) != 0 {
		t.Fatalf("expected empty suggestions, got %d", len(res.Suggestions))
	}
}

// TestAgentReplanProviderConstructionFailure: Replan maps getProvider failure
// to ReasonRequestFailed, matching Plan (007).
func TestAgentReplanProviderConstructionFailure(t *testing.T) {
	tax := mustTax(t)
	store := &fakeStore{cfg: Config{Provider: ProviderID("bogus"), APIKey: "k", Model: "m"}, set: true}
	svc := NewService(store, tax)
	input := Input{Profile: specProfile(), Path: specPath(), Adaptation: &AdaptationSummary{}}
	res, err := svc.Replan(context.Background(), input, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FallbackReason != ReasonRequestFailed {
		t.Fatalf("expected ReasonRequestFailed, got %s", res.FallbackReason)
	}
}

// TestAgentServiceConcurrentConfig exercises SaveConfig/ClearConfig/SetProvider/
// Status concurrently under -race (008). No race or panic is allowed and the
// final status snapshot must be consistent.
func TestAgentServiceConcurrentConfig(t *testing.T) {
	tax := mustTax(t)
	store := &fakeStore{}
	svc := NewService(store, tax)
	input := Input{Profile: specProfile(), Path: specPath()}

	const workers = 12
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc.SetProvider(&fakeProvider{text: `{"summary":"s"}`, err: nil})
			svc.SaveConfig(input, Config{Provider: ProviderGemini, APIKey: "k", Model: "m"})
			svc.ClearConfig(input)
			svc.Status(input)
		}()
	}
	wg.Wait()

	// Deterministic final state regardless of which goroutine's SaveConfig won.
	svc.ClearConfig(input)
	status, err := svc.Status(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status.Configured {
		t.Fatalf("expected not configured after concurrent clears, got configured")
	}
}
