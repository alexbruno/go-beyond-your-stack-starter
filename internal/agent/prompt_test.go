package agent

import (
	"strings"
	"testing"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

func notesPath() domain.PathView {
	next := 33
	return domain.PathView{
		State:          domain.StateInProgress,
		TotalCount:     2,
		CompletedCount: 0,
		NextStepID:     &next,
		Steps: []domain.PathStep{
			{
				Skill:      domain.Skill{ID: 33, Name: "Node.js"},
				Path:       []string{"JavaScript", "Node.js"},
				Role:       domain.RolePrerequisite,
				Completed:  false,
				StudyFocus: domain.FocusBuild,
				Note:       "latest summary",
				Notes: []domain.StepNote{
					{Text: strings.Repeat("x", 200), CreatedAt: "2026-12-08T10:00:00Z"}, // truncated to 120 runes
					{Text: "second note", CreatedAt: "2026-12-07T10:00:00Z"},
					{Text: "third note", CreatedAt: "2026-12-06T10:00:00Z"},
					{Text: "fourth note", CreatedAt: "2026-12-05T10:00:00Z"}, // bounded out (only 3 most recent)
				},
			},
			{
				Skill:      domain.Skill{ID: 113, Name: "Next.js"},
				Path:       []string{"JavaScript", "Node.js", "Next.js"},
				Role:       domain.RoleTarget,
				Completed:  false,
				StudyFocus: domain.FocusFoundation,
				Note:       "",
				Notes:      []domain.StepNote{},
			},
		},
	}
}

func plainProfile() domain.Profile {
	return domain.Profile{
		Skills: []domain.ProfileSkill{{SkillID: 7, Level: domain.Advanced, Years: 5, Note: ""}},
		Goal:   &domain.Goal{Type: domain.RoleType, Description: "Next.js", TargetSkills: []int{113}},
	}
}

// TestPlanUserPromptIncludesRecentNotes verifies the plan prompt shows the 3
// most recent timeline notes, each truncated to 120 runes, and stays bounded.
func TestPlanUserPromptIncludesRecentNotes(t *testing.T) {
	prompt := planUserPrompt(plainProfile(), notesPath())

	if !strings.Contains(prompt, "note=\"latest summary\"") {
		t.Fatalf("expected latest note summary in prompt, got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "recentNotes=[2026-12-08: ") {
		t.Fatalf("expected most recent note in recentNotes, got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "2026-12-07: second note") || !strings.Contains(prompt, "2026-12-06: third note") {
		t.Fatalf("expected second and third notes in recentNotes, got:\n%s", prompt)
	}
	if strings.Contains(prompt, "2026-12-05: fourth note") {
		t.Fatalf("expected fourth note bounded out of recentNotes, got:\n%s", prompt)
	}
	long := strings.Repeat("x", 121)
	if strings.Contains(prompt, long) {
		t.Fatalf("expected long note truncated to 120 runes, got:\n%s", prompt)
	}
	if !strings.Contains(prompt, strings.Repeat("x", 120)) {
		t.Fatalf("expected note truncated to exactly 120 runes, got:\n%s", prompt)
	}
}

// TestReplanUserPromptIncludesRecentNotes verifies the replan prompt carries
// the same bounded recent-notes context.
func TestReplanUserPromptIncludesRecentNotes(t *testing.T) {
	prompt := replanUserPrompt(plainProfile(), notesPath(), nil)

	if !strings.Contains(prompt, "recentNotes=[2026-12-08: ") {
		t.Fatalf("expected most recent note in replan prompt, got:\n%s", prompt)
	}
	if strings.Contains(prompt, "2026-12-05: fourth note") {
		t.Fatalf("expected fourth note bounded out in replan prompt, got:\n%s", prompt)
	}
	long := strings.Repeat("x", 121)
	if strings.Contains(prompt, long) {
		t.Fatalf("expected long note truncated to 120 runes in replan prompt, got:\n%s", prompt)
	}
}

// TestPlanUserPromptOmitsRecentNotesWhenNone verifies steps without timeline
// notes produce no recentNotes fragment.
func TestPlanUserPromptOmitsRecentNotesWhenNone(t *testing.T) {
	path := notesPath()
	path.Steps[0].Notes = []domain.StepNote{}
	prompt := planUserPrompt(plainProfile(), path)
	if strings.Contains(prompt, "recentNotes") {
		t.Fatalf("expected no recentNotes fragment without timeline notes, got:\n%s", prompt)
	}
}

// TestReplanUserPromptNextStepId asserts that the replan prompt renders the
// next step id as a bare integer when non-nil and as "none" when nil, and
// never leaks a heap-pointer address such as "0xc000...".
func TestReplanUserPromptNextStepId(t *testing.T) {
	profile := domain.Profile{}

	// Non-nil NextStepID: the integer is rendered, never a pointer address.
	next := 33
	path := domain.PathView{State: domain.StateInProgress, TotalCount: 2, CompletedCount: 1, NextStepID: &next}
	prompt := replanUserPrompt(profile, path, nil)
	if !strings.Contains(prompt, "nextStepId=33") {
		t.Fatalf("expected nextStepId=33 in prompt, got:\n%s", prompt)
	}
	if strings.Contains(prompt, "0xc") {
		t.Fatalf("pointer address leaked into prompt, got:\n%s", prompt)
	}

	// Nil NextStepID: "none" is rendered.
	pathNone := domain.PathView{State: domain.StateInProgress, TotalCount: 2, CompletedCount: 1}
	promptNone := replanUserPrompt(profile, pathNone, nil)
	if !strings.Contains(promptNone, "nextStepId=none") {
		t.Fatalf("expected nextStepId=none in prompt, got:\n%s", promptNone)
	}
	if strings.Contains(promptNone, "0xc") {
		t.Fatalf("pointer address leaked into prompt, got:\n%s", promptNone)
	}
}
