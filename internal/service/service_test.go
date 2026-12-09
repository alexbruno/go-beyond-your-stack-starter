package service

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/storage"
)

func mustTax(t *testing.T) *domain.Taxonomy {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "skills.json")
	data := `[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33},
		{"id": 52, "name": "Golang", "parent_id": null},
		{"id": 13, "name": "Docker", "parent_id": null}
	]`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	tax, err := domain.LoadTaxonomy(path)
	if err != nil {
		t.Fatal(err)
	}
	return tax
}

func TestServiceDeepCopyRead(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Beginner, Years: 1}}, nil); err != nil {
		t.Fatal(err)
	}
	p, err := svc.Profile()
	if err != nil {
		t.Fatal(err)
	}
	p.Skills[0].SkillID = 999 // mutate the copy
	got, _ := svc.Profile()
	if len(got.Skills) != 1 || got.Skills[0].SkillID != 7 {
		t.Fatal("Profile() returned aliased slice")
	}
}

func TestServiceSaveProfilePersistsAndClearsRemoval(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// Set a goal first (overrides require a goal).
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	// Set overrides with a removal.
	if _, err := svc.SetOverrides(nil, []int{113}); err != nil {
		t.Fatal(err)
	}
	gv, _ := svc.Gap()
	if len(gv.Removed) != 1 || gv.Removed[0].ID != 113 {
		t.Fatalf("expected removed [113], got %+v", gv.Removed)
	}

	// Now set 113 as a goal target -> removal cleared.
	_, err = svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "Go backend", TargetSkills: []int{113}})
	if err != nil {
		t.Fatal(err)
	}
	gv, _ = svc.Gap()
	if len(gv.Removed) != 0 {
		t.Fatalf("expected removal cleared, got %+v", gv.Removed)
	}
	found := false
	for _, s := range gv.Automatic {
		if s.ID == 113 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected 113 in automatic, got %+v", gv.Automatic)
	}
}

func TestServicePersistenceAcrossInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	fs := storage.NewFileStore(path)
	tax := mustTax(t)
	svc, err := NewService(fs, tax)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Beginner, Years: 1}},
		&domain.Goal{Type: domain.RoleType, Description: "Go backend", TargetSkills: []int{52}})
	if err != nil {
		t.Fatal(err)
	}

	// New service backed by the same file should see the same profile.
	svc2, err := NewService(fs, tax)
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc2.Profile()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Skills) != 1 || p.Skills[0].SkillID != 7 {
		t.Fatalf("expected persisted skill, got %+v", p.Skills)
	}
	if p.Goal == nil || p.Goal.Type != domain.RoleType {
		t.Fatalf("expected persisted goal, got %+v", p.Goal)
	}
}

func TestServiceSetOverridesGoalRequired(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SetOverrides([]int{13}, nil)
	if err == nil {
		t.Fatal("expected goal_required error")
	}
}

func TestServiceGapView(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	gv, err := svc.Gap()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids(gv.Automatic), []int{7, 33, 113}) {
		t.Fatalf("automatic = %v", ids(gv.Automatic))
	}
	if len(gv.Effective) != 3 {
		t.Fatalf("effective = %v", ids(gv.Effective))
	}
}

func TestServiceGapEmptyWithoutGoal(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// Set a goal with an override.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetOverrides([]int{13}, nil); err != nil {
		t.Fatal(err)
	}
	gv, _ := svc.Gap()
	if len(gv.Effective) == 0 {
		t.Fatal("expected non-empty effective with goal")
	}

	// Clear the goal.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{}, nil); err != nil {
		t.Fatal(err)
	}
	gv, _ = svc.Gap()
	if len(gv.Automatic) != 0 {
		t.Fatalf("expected empty automatic without goal, got %v", ids(gv.Automatic))
	}
	if len(gv.Effective) != 0 {
		t.Fatalf("expected empty effective without goal, got %v", ids(gv.Effective))
	}
	// added/removed are still echoed.
	if len(gv.Added) != 1 || gv.Added[0].ID != 13 {
		t.Fatalf("expected added echoed [13], got %v", ids(gv.Added))
	}
}

func ids(skills []domain.Skill) []int {
	out := make([]int, 0, len(skills))
	for _, s := range skills {
		out = append(out, s.ID)
	}
	return out
}

func TestServicePathNoGoal(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	pv, err := svc.Path()
	if err != nil {
		t.Fatal(err)
	}
	if pv.State != domain.StateNoGoal {
		t.Fatalf("expected no_goal, got %s", pv.State)
	}
	if len(pv.Steps) != 0 {
		t.Fatalf("expected no steps without a goal, got %d", len(pv.Steps))
	}
}

func TestServicePathSpecExample(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	// Profile: JavaScript(7) Advanced. Goal target: Next.js(113).
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "Next.js", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	pv, err := svc.Path()
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(domainSlice(pv.Steps)); !sliceEqInts(got, []int{33, 113}) {
		t.Fatalf("expected order [33, 113], got %v", got)
	}
	if pv.NextStepID == nil || *pv.NextStepID != 33 {
		t.Fatalf("expected nextStepId 33, got %v", pv.NextStepID)
	}
	if pv.State != domain.StateInProgress || pv.Percent != 0 {
		t.Fatalf("expected in_progress 0%%, got %s %d%%", pv.State, pv.Percent)
	}
}

func TestServicePathProgressPersistedAndRestored(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	// Complete Node.js(33).
	if _, err := svc.UpdateStep(33, true, strPtr("done")); err != nil {
		t.Fatal(err)
	}
	pv, _ := svc.Path()
	if pv.CompletedCount != 1 || pv.Percent != 50 {
		t.Fatalf("expected 1/2 50%%, got %d/%d %d%%", pv.CompletedCount, pv.TotalCount, pv.Percent)
	}
	if pv.NextStepID == nil || *pv.NextStepID != 113 {
		t.Fatalf("expected nextStepId 113, got %v", pv.NextStepID)
	}

	// Clear the goal to archive Node.js from the path; progress preserved.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		nil); err != nil {
		t.Fatal(err)
	}
	pv, _ = svc.Path()
	if pv.State != domain.StateNoGoal || len(pv.Steps) != 0 {
		t.Fatalf("expected no_goal empty path, got %s %d steps", pv.State, len(pv.Steps))
	}
	prof, _ := svc.Profile()
	if _, ok := prof.Progress[33]; !ok {
		t.Fatal("expected progress for 33 to be preserved after leaving path")
	}

	// Restore Node.js as a target -> progress restored.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	pv, _ = svc.Path()
	if len(pv.Steps) != 2 || pv.Steps[0].Skill.ID != 33 || !pv.Steps[0].Completed ||
		pv.Steps[1].Skill.ID != 113 {
		t.Fatalf("expected restored completed step 33 then 113, got %+v", pv.Steps)
	}
	if pv.Percent != 50 {
		t.Fatalf("expected 50%%, got %d", pv.Percent)
	}
}

func TestServiceUpdateStepValidation(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// No goal -> goal_required.
	var verr error
	if _, verr = svc.UpdateStep(113, true, strPtr("x")); verr == nil {
		t.Fatal("expected goal_required")
	}
	if code(verr) != "goal_required" {
		t.Fatalf("expected goal_required, got %v", verr)
	}

	// Set a goal and own JavaScript(7), so 7 is not in the gap.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	// Inactive skill -> step_not_found (7 is owned, not in gap).
	if _, verr = svc.UpdateStep(7, true, strPtr("x")); verr == nil {
		t.Fatal("expected step_not_found for owned skill")
	}
	if code(verr) != "step_not_found" {
		t.Fatalf("expected step_not_found, got %v", verr)
	}

	// Over-long note -> invalid_note.
	longNote := string(make([]rune, domain.MaxNoteRunes+1))
	if _, verr = svc.UpdateStep(113, true, strPtr(longNote)); verr == nil {
		t.Fatal("expected invalid_note")
	}
	if code(verr) != "invalid_note" {
		t.Fatalf("expected invalid_note, got %v", verr)
	}
}

func TestServiceUpdateStepNoteTrimmedBeforeLengthCheck(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	// Padded 280-rune note: trimmed to fit, accepted.
	padded280 := "   " + strings.Repeat("a", 277) + "   " // 283 raw, 277 after trim
	if len([]rune(padded280)) != 283 {
		t.Fatalf("test fixture setup: expected raw 283 runes, got %d", len([]rune(padded280)))
	}
	if _, err := svc.UpdateStep(33, true, strPtr(padded280)); err != nil {
		t.Fatalf("expected padded 280-rune note accepted, got %v", err)
	}
	prof, _ := svc.Profile()
	if prof.Progress[33].Note != strings.Repeat("a", 277) {
		t.Fatalf("expected note trimmed to 277 runes, got %q", prof.Progress[33].Note)
	}

	// 281 runes after trim: rejected.
	over281 := strings.Repeat("a", 281)
	_, err281 := svc.UpdateStep(113, true, strPtr(over281))
	if err281 == nil {
		t.Fatal("expected invalid_note for 281-rune note")
	}
	if code(err281) != "invalid_note" {
		t.Fatalf("expected invalid_note, got %v", err281)
	}
}

func TestServiceUpdateStepRoundTrip(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	// Complete Node.js(33) with a note.
	pv, err := svc.UpdateStep(33, true, strPtr("  finished the tutorial  "))
	if err != nil {
		t.Fatal(err)
	}
	if pv.NextStepID == nil || *pv.NextStepID != 113 {
		t.Fatalf("expected nextStepId 113, got %v", pv.NextStepID)
	}
	if pv.Percent != 50 {
		t.Fatalf("expected 50%%, got %d", pv.Percent)
	}
	// Note is trimmed.
	prof, _ := svc.Profile()
	if prof.Progress[33].Note != "finished the tutorial" {
		t.Fatalf("expected trimmed note, got %q", prof.Progress[33].Note)
	}

	// Unmark with empty note -> entry deleted.
	pv, err = svc.UpdateStep(33, false, strPtr(""))
	if err != nil {
		t.Fatal(err)
	}
	prof, _ = svc.Profile()
	if _, ok := prof.Progress[33]; ok {
		t.Fatal("expected progress entry deleted on unmark with no note")
	}
	if pv.NextStepID == nil || *pv.NextStepID != 33 {
		t.Fatalf("expected nextStepId back to 33, got %v", pv.NextStepID)
	}

	// Unmark with a note -> entry kept, completed=false.
	pv, err = svc.UpdateStep(33, false, strPtr("paused"))
	if err != nil {
		t.Fatal(err)
	}
	prof, _ = svc.Profile()
	if prog := prof.Progress[33]; prog.Completed || prog.Note != "paused" {
		t.Fatalf("expected incomplete with note 'paused', got %+v", prog)
	}
}

func TestServiceProfileDeepCopiesProgress(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Beginner, Years: 1}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateStep(33, true, strPtr("note")); err != nil {
		t.Fatal(err)
	}
	p, err := svc.Profile()
	if err != nil {
		t.Fatal(err)
	}
	// Mutate the returned map.
	delete(p.Progress, 33)
	p2, _ := svc.Profile()
	if _, ok := p2.Progress[33]; !ok || !p2.Progress[33].Completed {
		t.Fatal("Profile() returned aliased progress map")
	}
}

// TestServiceConcurrentSaveProfileAndUpdateStep ensures a concurrent
// SaveProfile cannot clobber a step completion persisted by UpdateStep
// (regression guard: progress must be read inside the lock).
func TestServiceConcurrentSaveProfileAndUpdateStep(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	// Goal target Next.js(113); JavaScript(7) owned.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	const rounds = 200
	var wg sync.WaitGroup
	wg.Add(2)
	var updateErr, saveErr error
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			if _, err := svc.UpdateStep(33, true, strPtr("racer")); err != nil {
				updateErr = err
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
				&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
				saveErr = err
				return
			}
		}
	}()
	wg.Wait()

	if updateErr != nil {
		t.Fatalf("UpdateStep failed: %v", updateErr)
	}
	if saveErr != nil {
		t.Fatalf("SaveProfile failed: %v", saveErr)
	}

	prof, err := svc.Profile()
	if err != nil {
		t.Fatal(err)
	}
	if !prof.Progress[33].Completed {
		t.Fatal("completion was lost by a concurrent SaveProfile")
	}
}

// domainSlice converts []domain.PathStep to []domain.Skill for id comparison.
func domainSlice(steps []domain.PathStep) []domain.Skill {
	out := make([]domain.Skill, len(steps))
	for i, s := range steps {
		out[i] = s.Skill
	}
	return out
}

func sliceEqInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// strPtr returns a pointer to s, used for the optional note parameter.
func strPtr(s string) *string {
	return &s
}

// code extracts the validation error code from an error.
func code(err error) string {
	if err == nil {
		return ""
	}
	ve, ok := domain.AsValidationError(err)
	if !ok {
		return ""
	}
	return ve.Code
}

func TestServiceTrimBeforeStorage(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	_, err = svc.SaveProfile([]domain.ProfileSkill{{
		SkillID: 7,
		Level:   domain.Beginner,
		Years:   1,
		Note:    "  hello  ",
	}},
		&domain.Goal{Type: domain.RoleType, Description: "  Go backend  ", TargetSkills: []int{52}})
	if err != nil {
		t.Fatal(err)
	}

	p, err := svc.Profile()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Skills) != 1 || p.Skills[0].Note != "hello" {
		t.Fatalf("expected trimmed note 'hello', got %q", p.Skills[0].Note)
	}
	if p.Goal == nil || p.Goal.Description != "Go backend" {
		t.Fatalf("expected trimmed description 'Go backend', got %q", p.Goal.Description)
	}
}

func TestServiceSaveProfileFiltersAddedOwned(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// Add Docker (13) to gap overrides first (requires a goal).
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetOverrides([]int{13}, nil); err != nil {
		t.Fatal(err)
	}
	gv, _ := svc.Gap()
	if len(gv.Added) != 1 || gv.Added[0].ID != 13 {
		t.Fatalf("expected added [13], got %v", ids(gv.Added))
	}

	// Now save a profile that owns Docker (13) -> added must be filtered out.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 13, Level: domain.Beginner, Years: 1}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	gv, _ = svc.Gap()
	if len(gv.Added) != 0 {
		t.Fatalf("expected added to be empty (13 now owned), got %v", ids(gv.Added))
	}
}

func TestServiceAddStepNoteTimelineAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	fs := storage.NewFileStore(path)
	tax := mustTax(t)
	svc, err := NewService(fs, tax)
	if err != nil {
		t.Fatal(err)
	}

	// No goal -> goal_required.
	if _, err := svc.AddStepNote(33, "note"); code(err) != "goal_required" {
		t.Fatalf("expected goal_required, got %v", err)
	}

	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	// Inactive skill -> step_not_found.
	if _, err := svc.AddStepNote(7, "note"); code(err) != "step_not_found" {
		t.Fatalf("expected step_not_found, got %v", err)
	}

	// Blank or whitespace-only -> invalid_note.
	for _, blank := range []string{"", "   ", "\t\n"} {
		if _, err := svc.AddStepNote(33, blank); code(err) != "invalid_note" {
			t.Fatalf("blank %q: expected invalid_note, got %v", blank, err)
		}
	}

	// Over-long -> invalid_note.
	if _, err := svc.AddStepNote(33, strings.Repeat("a", domain.MaxNoteRunes+1)); code(err) != "invalid_note" {
		t.Fatalf("over-long: expected invalid_note, got %v", err)
	}

	// Padded 280 runes is accepted after trimming.
	padded := "  " + strings.Repeat("a", domain.MaxNoteRunes) + "  "
	if _, err := svc.AddStepNote(113, padded); err != nil {
		t.Fatalf("expected padded 280-rune note accepted, got %v", err)
	}

	// Add two notes to step 33 and verify newest-first order, RFC3339 timestamp, and persistence.
	pv, err := svc.AddStepNote(33, "  first takeaway  ")
	if err != nil {
		t.Fatal(err)
	}
	pv, err = svc.AddStepNote(33, "second takeaway")
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Steps) != 2 || pv.Steps[0].Skill.ID != 33 {
		t.Fatalf("unexpected steps: %+v", pv.Steps)
	}
	notes := pv.Steps[0].Notes
	if len(notes) != 2 || notes[0].Text != "second takeaway" || notes[1].Text != "first takeaway" {
		t.Fatalf("expected newest-first [second, first], got %+v", notes)
	}
	for i, n := range notes {
		if _, err := time.Parse(time.RFC3339, n.CreatedAt); err != nil {
			t.Fatalf("note[%d] invalid RFC3339 timestamp %q: %v", i, n.CreatedAt, err)
		}
	}
	if pv.Steps[0].Note != "second takeaway" {
		t.Fatalf("expected latest note summary 'second takeaway', got %q", pv.Steps[0].Note)
	}

	// Reload from FileStore and verify notes persisted cleanly.
	svc2, err := NewService(fs, tax)
	if err != nil {
		t.Fatal(err)
	}
	pv2, err := svc2.Path()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pv2.Steps[0].Notes, notes) {
		t.Fatalf("persisted notes mismatch: got %+v, want %+v", pv2.Steps[0].Notes, notes)
	}
}

func TestServiceAddStepNoteCap(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	// Step 33 (Node.js) is an active path step.
	if _, err := svc.UpdateStep(33, true, strPtr("done")); err != nil {
		t.Fatal(err)
	}

	// Add 199 notes -> accepted, 199 total.
	for i := 0; i < 199; i++ {
		if _, err := svc.AddStepNote(33, fmt.Sprintf("note %d", i)); err != nil {
			t.Fatalf("note %d: unexpected error: %v", i, err)
		}
	}
	prof, _ := svc.Profile()
	if len(prof.Progress[33].Notes) != 199 {
		t.Fatalf("expected 199 notes, got %d", len(prof.Progress[33].Notes))
	}

	// The 200th note is accepted.
	if _, err := svc.AddStepNote(33, "note 199"); err != nil {
		t.Fatalf("expected 200th note accepted, got %v", err)
	}
	prof, _ = svc.Profile()
	if len(prof.Progress[33].Notes) != 200 {
		t.Fatalf("expected 200 notes, got %d", len(prof.Progress[33].Notes))
	}

	// The 201st note is rejected; the timeline stays at 200 (no silent drop).
	if _, err := svc.AddStepNote(33, "note 200"); err == nil {
		t.Fatal("expected invalid_note for the 201st note")
	} else if code(err) != "invalid_note" {
		t.Fatalf("expected invalid_note, got %v", err)
	}
	prof, _ = svc.Profile()
	if len(prof.Progress[33].Notes) != 200 {
		t.Fatalf("expected timeline to stay at 200, got %d", len(prof.Progress[33].Notes))
	}
}

func TestServiceUpdateStepPreservesNotesAndDeepCopies(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.AddStepNote(33, "milestone 1"); err != nil {
		t.Fatal(err)
	}

	// Marking completed preserves Notes.
	pv, err := svc.UpdateStep(33, true, strPtr("done"))
	if err != nil {
		t.Fatal(err)
	}
	if !pv.Steps[0].Completed || len(pv.Steps[0].Notes) != 1 || pv.Steps[0].Notes[0].Text != "milestone 1" {
		t.Fatalf("expected completed step to preserve notes, got %+v", pv.Steps[0])
	}

	// Unmarking with empty note still preserves entry and Notes because len(Notes) > 0.
	pv, err = svc.UpdateStep(33, false, strPtr(""))
	if err != nil {
		t.Fatal(err)
	}
	if pv.Steps[0].Completed || len(pv.Steps[0].Notes) != 1 || pv.Steps[0].Notes[0].Text != "milestone 1" {
		t.Fatalf("expected unmark to preserve notes, got %+v", pv.Steps[0])
	}

	// Profile() deep-copies Notes slice.
	prof, err := svc.Profile()
	if err != nil {
		t.Fatal(err)
	}
	prof.Progress[33].Notes[0].Text = "mutated"
	prof2, err := svc.Profile()
	if err != nil {
		t.Fatal(err)
	}
	if prof2.Progress[33].Notes[0].Text != "milestone 1" {
		t.Fatal("Profile() aliased StepProgress.Notes slice")
	}
}

func TestServiceBeginnerTargetEntersGapAndPath(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// Profile:
	// - JavaScript(7): Beginner (prerequisite of Node.js -> partial, enters gap & path)
	// - Node.js(33): Beginner (explicitly targeted -> enters gap & path)
	// - Golang(52): Intermediate (explicitly targeted -> covered, excluded from gap)
	// - Docker(13): Advanced (explicitly targeted -> covered, excluded from gap)
	skills := []domain.ProfileSkill{
		{SkillID: 7, Level: domain.Beginner, Years: 1},
		{SkillID: 33, Level: domain.Beginner, Years: 0},
		{SkillID: 52, Level: domain.Intermediate, Years: 2},
		{SkillID: 13, Level: domain.Advanced, Years: 4},
	}
	goal := &domain.Goal{
		Type:         domain.RoleType,
		Description:  "Upskill Node.js and consolidate backend",
		TargetSkills: []int{33, 52, 13},
	}
	if _, err := svc.SaveProfile(skills, goal); err != nil {
		t.Fatal(err)
	}

	gv, err := svc.Gap()
	if err != nil {
		t.Fatal(err)
	}
	// Beginner JavaScript(7) is no longer covered: it enters the gap as a
	// prerequisite of targeted Node.js(33). Covered 52/13 are excluded.
	if got := ids(gv.Automatic); !sliceEqInts(got, []int{7, 33}) {
		t.Fatalf("expected automatic [7 33], got %v", got)
	}
	if got := ids(gv.Effective); !sliceEqInts(got, []int{7, 33}) {
		t.Fatalf("expected effective [7 33], got %v", got)
	}

	pv, err := svc.Path()
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(domainSlice(pv.Steps)); !sliceEqInts(got, []int{7, 33}) {
		t.Fatalf("expected path steps [7 33], got %v", got)
	}
	if pv.Steps[0].Skill.ID != 7 || pv.Steps[0].Role != domain.RolePrerequisite {
		t.Fatalf("expected step 7 prerequisite, got %+v", pv.Steps[0])
	}
	if pv.Steps[1].Skill.ID != 33 || pv.Steps[1].Role != domain.RoleTarget {
		t.Fatalf("expected step 33 target, got %+v", pv.Steps[1])
	}
	// Step 33's Beginner ancestor 7 is pending (blocking), focus foundation.
	if got := ids(pv.Steps[1].PendingPrerequisites); !sliceEqInts(got, []int{7}) {
		t.Fatalf("expected step 33 pending [7], got %v", got)
	}
	if pv.Steps[1].StudyFocus != domain.FocusFoundation {
		t.Fatalf("expected foundation focus for step 33, got %s", pv.Steps[1].StudyFocus)
	}
	if pv.State != domain.StateInProgress || pv.Percent != 0 {
		t.Fatalf("expected in_progress 0%%, got %s %d%%", pv.State, pv.Percent)
	}

	// Completing the target 33 leaves the prerequisite 7 incomplete -> in progress.
	pv, err = svc.UpdateStep(33, true, strPtr("upskilled to intermediate"))
	if err != nil {
		t.Fatalf("UpdateStep(33): %v", err)
	}
	if pv.CompletedCount != 1 || pv.State != domain.StateInProgress {
		t.Fatalf("expected 1/2 in_progress after completing 33, got %+v", pv)
	}

	// Completing the prerequisite 7 reaches complete.
	pv, err = svc.UpdateStep(7, true, strPtr("learned javascript"))
	if err != nil {
		t.Fatalf("UpdateStep(7): %v", err)
	}
	if pv.CompletedCount != 2 || pv.State != domain.StateComplete || pv.Percent != 100 {
		t.Fatalf("expected 2/2 complete, got %+v", pv)
	}
}

func TestServiceBeginnerPrerequisiteIsPartial(t *testing.T) {
	// Reported scenario: a Beginner profile skill that is a prerequisite of a
	// goal target is partial (not covered), so it enters the effective gap
	// and the learning path.
	dir := t.TempDir()
	path := filepath.Join(dir, "skills.json")
	const data = `[
		{"id": 92, "name": "SQL", "parent_id": null},
		{"id": 14, "name": "PostgreSQL", "parent_id": 92}
	]`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	tax, err := domain.LoadTaxonomy(path)
	if err != nil {
		t.Fatal(err)
	}

	store := &FakeStore{}
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// Profile: SQL(92) at Beginner. Goal target: PostgreSQL(14).
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 92, Level: domain.Beginner, Years: 1}},
		&domain.Goal{Type: domain.RoleType, Description: "Learn PostgreSQL", TargetSkills: []int{14}}); err != nil {
		t.Fatal(err)
	}

	gv, err := svc.Gap()
	if err != nil {
		t.Fatal(err)
	}
	// SQL(92) is Beginner -> not covered -> appears in the gap alongside 14.
	if got := ids(gv.Automatic); !sliceEqInts(got, []int{92, 14}) {
		t.Fatalf("expected automatic [92 14], got %v", got)
	}
	if got := ids(gv.Effective); !sliceEqInts(got, []int{92, 14}) {
		t.Fatalf("expected effective [92 14], got %v", got)
	}

	pv, err := svc.Path()
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(domainSlice(pv.Steps)); !sliceEqInts(got, []int{92, 14}) {
		t.Fatalf("expected path steps [92 14], got %v", got)
	}
	if pv.Steps[0].Skill.ID != 92 || pv.Steps[0].Role != domain.RolePrerequisite {
		t.Fatalf("expected step 92 prerequisite, got %+v", pv.Steps[0])
	}
	if pv.Steps[1].Skill.ID != 14 || pv.Steps[1].Role != domain.RoleTarget {
		t.Fatalf("expected step 14 target, got %+v", pv.Steps[1])
	}
	if pv.State != domain.StateInProgress || pv.Percent != 0 {
		t.Fatalf("expected in_progress 0%%, got %s %d%%", pv.State, pv.Percent)
	}
}

func TestServicePromoteAbsentAddsIntermediate(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	// Goal target Next.js(113); no skills owned -> path steps [7, 33, 113].
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	// Complete step 33 (Node.js).
	if _, err := svc.UpdateStep(33, true, strPtr("done")); err != nil {
		t.Fatal(err)
	}

	pv, err := svc.PromoteStep(33)
	if err != nil {
		t.Fatalf("PromoteStep(33): %v", err)
	}
	prof := pv.Profile
	var got *domain.ProfileSkill
	for i := range prof.Skills {
		if prof.Skills[i].SkillID == 33 {
			got = &prof.Skills[i]
		}
	}
	if got == nil {
		t.Fatalf("expected skill 33 promoted into profile, got %+v", prof.Skills)
	}
	if got.Level != domain.Intermediate || got.Years != 0 || got.Note != "" {
		t.Fatalf("expected Intermediate Years=0 Note=\"\", got %+v", got)
	}
}

func TestServicePromoteBeginnerPreservesYearsAndNote(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	// Skill 33 must be the goal target: coveredProfileSkills keeps a Beginner
	// skill in the gap only when it is itself targeted, so this is the only way
	// an owned Beginner skill is also an active path step.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 33, Level: domain.Beginner, Years: 2, Note: "learning"}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{33}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateStep(33, true, strPtr("done")); err != nil {
		t.Fatalf("UpdateStep(33): %v", err)
	}

	pv, err := svc.PromoteStep(33)
	if err != nil {
		t.Fatalf("PromoteStep(33): %v", err)
	}
	prof := pv.Profile
	if len(prof.Skills) != 1 {
		t.Fatalf("expected 1 skill, got %+v", prof.Skills)
	}
	sk := prof.Skills[0]
	if sk.SkillID != 33 || sk.Level != domain.Intermediate || sk.Years != 2 || sk.Note != "learning" {
		t.Fatalf("expected upgraded Intermediate preserving Years=2 Note='learning', got %+v", sk)
	}

	// Promotion graduates the skill out of the effective gap (D15 interaction).
	// The unowned ancestor JavaScript(7) remains missing, but 33 must be gone.
	gv, err := svc.Gap()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range gv.Effective {
		if s.ID == 33 {
			t.Fatalf("expected 33 to leave the effective gap after promotion, got %v", ids(gv.Effective))
		}
	}
}

func TestServicePromoteAlreadyPromoted(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	for _, level := range []domain.Proficiency{domain.Intermediate, domain.Advanced} {
		// The level guard runs before the step guards: an owned Intermediate or
		// Advanced skill is always covered, so it is never an active path step.
		if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 33, Level: level, Years: 3, Note: "n"}},
			&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.PromoteStep(33); code(err) != "already_promoted" {
			t.Fatalf("level %s: expected already_promoted, got %v", level, err)
		}

		prof, err := svc.Profile()
		if err != nil {
			t.Fatal(err)
		}
		if len(prof.Skills) != 1 {
			t.Fatalf("level %s: expected profile untouched, got %+v", level, prof.Skills)
		}
		got := prof.Skills[0]
		if got.SkillID != 33 || got.Level != level || got.Years != 3 || got.Note != "n" {
			t.Fatalf("level %s: expected profile untouched, got %+v", level, got)
		}
	}
}

func TestServicePromoteGoalRequired(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PromoteStep(33); code(err) != "goal_required" {
		t.Fatalf("expected goal_required, got %v", err)
	}
}

func TestServicePromoteInactiveStep(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	// Goal target Golang(52, root). Skill 33 is not an ancestor/target -> inactive.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{52}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PromoteStep(33); code(err) != "step_not_found" {
		t.Fatalf("expected step_not_found, got %v", err)
	}
}

func TestServicePromoteIncompleteStep(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	// Goal target Next.js(113); step 33 active but not completed.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PromoteStep(33); code(err) != "step_not_completed" {
		t.Fatalf("expected step_not_completed, got %v", err)
	}
}

func TestServicePromoteRemovesOverrides(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetOverrides([]int{33, 13}, []int{7}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateStep(33, true, strPtr("done")); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.PromoteStep(33); err != nil {
		t.Fatalf("PromoteStep(33): %v", err)
	}
	gv, err := svc.Gap()
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(gv.Added); !sliceEqInts(got, []int{13}) {
		t.Fatalf("expected added [13] (33 removed), got %v", got)
	}
	if got := ids(gv.Removed); !sliceEqInts(got, []int{7}) {
		t.Fatalf("expected removed [7], got %v", got)
	}
}

func TestServiceUpdateStepOmitsNotePreservesExisting(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	// Complete step 33 with a note.
	if _, err := svc.UpdateStep(33, true, strPtr("original note")); err != nil {
		t.Fatal(err)
	}
	prof, _ := svc.Profile()
	if prof.Progress[33].Note != "original note" {
		t.Fatalf("expected note 'original note', got %q", prof.Progress[33].Note)
	}

	// Omit the note on a later completion update: the existing note is preserved.
	if _, err := svc.UpdateStep(33, true, nil); err != nil {
		t.Fatal(err)
	}
	prof, _ = svc.Profile()
	if prog := prof.Progress[33]; !prog.Completed || prog.Note != "original note" {
		t.Fatalf("expected completed=true and note preserved, got %+v", prog)
	}
}

func TestServiceUpdateStepExplicitEmptyNoteClears(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.UpdateStep(33, true, strPtr("original note")); err != nil {
		t.Fatal(err)
	}

	// Explicitly clear the note while staying completed.
	if _, err := svc.UpdateStep(33, true, strPtr("")); err != nil {
		t.Fatal(err)
	}
	prof, _ := svc.Profile()
	if prog := prof.Progress[33]; !prog.Completed || prog.Note != "" {
		t.Fatalf("expected completed=true and note cleared, got %+v", prog)
	}
}

func TestServiceUpdateStepOmitsNoteUnmarkDropsEntry(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}

	// Fresh step with no note ever set: unmark omitting the note drops the entry.
	if _, err := svc.UpdateStep(33, false, nil); err != nil {
		t.Fatal(err)
	}
	prof, _ := svc.Profile()
	if _, ok := prof.Progress[33]; ok {
		t.Fatal("expected progress entry deleted on unmark with omitted note and no timeline entries")
	}
}
