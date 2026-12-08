package service

import (
	"sync"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

// Store is the consumer-owned persistence seam. A real database can replace
// the JSON file adapter without touching domain or HTTP code.
type Store interface {
	Load() (domain.Profile, error)
	Save(profile domain.Profile) error
}

// FakeStore is an in-memory Store implementation for tests.
type FakeStore struct {
	mu   sync.Mutex
	prof domain.Profile
}

func (f *FakeStore) Load() (domain.Profile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return cloneProfile(f.prof), nil
}

func (f *FakeStore) Save(profile domain.Profile) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prof = cloneProfile(profile)
	return nil
}

func cloneProfile(p domain.Profile) domain.Profile {
	skills := make([]domain.ProfileSkill, len(p.Skills))
	copy(skills, p.Skills)
	var g *domain.Goal
	if p.Goal != nil {
		clone := *p.Goal
		clone.TargetSkills = append([]int{}, p.Goal.TargetSkills...)
		g = &clone
	}
	added := append([]int{}, p.GapOverrides.Added...)
	removed := append([]int{}, p.GapOverrides.Removed...)
	return domain.Profile{
		Skills:       skills,
		Goal:         g,
		GapOverrides: domain.GapOverrides{Added: added, Removed: removed},
		Progress:     cloneProgress(p.Progress),
	}
}

// cloneProgress returns a deep copy of a progress map. The result is never nil.
func cloneProgress(src map[int]domain.StepProgress) map[int]domain.StepProgress {
	if src == nil {
		return map[int]domain.StepProgress{}
	}
	out := make(map[int]domain.StepProgress, len(src))
	for id, prog := range src {
		if len(prog.Notes) > 0 {
			notes := make([]domain.StepNote, len(prog.Notes))
			copy(notes, prog.Notes)
			prog.Notes = notes
		} else {
			prog.Notes = nil
		}
		out[id] = prog
	}
	return out
}
