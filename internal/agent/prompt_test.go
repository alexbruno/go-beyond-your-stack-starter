package agent

import (
	"strings"
	"testing"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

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
