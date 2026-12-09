package agent

import (
	"testing"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

// copyPath returns a shallow copy of path whose per-step Notes slices are
// copied, so mutations don't alias the input.
func copyPath(path domain.PathView) domain.PathView {
	steps := make([]domain.PathStep, len(path.Steps))
	copy(steps, path.Steps)
	for i := range steps {
		steps[i].Notes = append([]domain.StepNote{}, path.Steps[i].Notes...)
	}
	path.Steps = steps
	return path
}

func TestFingerprintIncludesStepNotes(t *testing.T) {
	prof := specProfile()
	path := specPath()

	base := Fingerprint(prof, path)
	if base == "" {
		t.Fatal("empty fingerprint")
	}
	// Stability for identical inputs.
	if Fingerprint(prof, path) != base {
		t.Fatal("fingerprint not stable for identical inputs")
	}

	// Adding a timeline note to a step must change the fingerprint.
	withNote := copyPath(path)
	withNote.Steps[0].Notes = []domain.StepNote{
		{Text: "reviewed variables and types", CreatedAt: "2026-12-08T09:00:00Z"},
	}
	if fp := Fingerprint(prof, withNote); fp == base {
		t.Fatalf("expected fingerprint to change when a note is added, got %s", fp)
	}

	// Adding another note must change it again.
	withNote.Steps[0].Notes = append(withNote.Steps[0].Notes, domain.StepNote{
		Text: "practiced interfaces", CreatedAt: "2026-12-09T09:00:00Z",
	})
	if fp := Fingerprint(prof, withNote); fp == Fingerprint(prof, copyPath(path)) {
		t.Fatal("expected fingerprint to differ from the no-note baseline")
	}
	if fp := Fingerprint(prof, withNote); fp != Fingerprint(prof, withNote) {
		t.Fatal("fingerprint not stable for identical notes")
	}

	// Removing the note returns to the baseline fingerprint.
	if fp := Fingerprint(prof, path); fp != base {
		t.Fatalf("expected baseline fingerprint %s, got %s", base, fp)
	}
}
