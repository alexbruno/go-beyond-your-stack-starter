package service

import (
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

// GapView is the service-level gap payload, resolving override IDs to skills.
type GapView struct {
	Automatic []domain.Skill `json:"automatic"`
	Added     []domain.Skill `json:"added"`
	Removed   []domain.Skill `json:"removed"`
	Effective []domain.Skill `json:"effective"`
}

// PromoteView is the consistent snapshot returned by PromoteStep: the updated
// profile plus the recomputed gap and path, all under one lock.
type PromoteView struct {
	Profile domain.Profile
	Gap     GapView
	Path    domain.PathView
}

// Service holds the in-memory profile guarded by a mutex and persists it via
// a Store. It is the single owner of the state file.
type Service struct {
	mu      sync.RWMutex
	store   Store
	tax     *domain.Taxonomy
	profile domain.Profile
}

// NewService loads the profile once from store.
func NewService(store Store, tax *domain.Taxonomy) (*Service, error) {
	profile, err := store.Load()
	if err != nil {
		return nil, fmt.Errorf("load state: %w", err)
	}
	return &Service{store: store, tax: tax, profile: profile}, nil
}

// Profile returns a deep copy of the current profile.
func (s *Service) Profile() (domain.Profile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneProfile(s.profile), nil
}

// Snapshot returns the current profile and path under a single RLock so the
// agent layer can build a consistent Input (profile + path + fingerprint).
func (s *Service) Snapshot() (domain.Profile, domain.PathView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pv := s.pathLocked()
	return cloneProfile(s.profile), pv, nil
}

// SaveProfile replaces skills and goal, preserving gap overrides except that
// each target ID is removed from Removed (latest intent).
func (s *Service) SaveProfile(skills []domain.ProfileSkill, goal *domain.Goal) (domain.Profile, error) {
	// Trim whitespace before validation and storage (SPEC §9).
	for i := range skills {
		skills[i].Note = strings.TrimSpace(skills[i].Note)
	}
	if goal != nil {
		goal.Description = strings.TrimSpace(goal.Description)
	}

	profile := domain.Profile{
		Skills: skills,
		Goal:   goal,
		GapOverrides: domain.GapOverrides{
			Added:   []int{},
			Removed: []int{},
		},
	}
	if err := domain.ValidateProfile(profile, s.tax); err != nil {
		return domain.Profile{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Preserve progress from the current profile (deep-copied under the lock so
	// a concurrent UpdateStep cannot be lost). SPEC §8.5 / §9.
	profile.Progress = cloneProgress(s.profile.Progress)

	// Preserve existing overrides, clearing each target from Removed (latest intent).
	removed := make([]int, 0, len(s.profile.GapOverrides.Removed))
	removedSet := make(map[int]struct{})
	if goal != nil {
		for _, id := range goal.TargetSkills {
			removedSet[id] = struct{}{}
		}
	}
	for _, id := range s.profile.GapOverrides.Removed {
		if _, ok := removedSet[id]; !ok {
			removed = append(removed, id)
		}
	}

	// Keep added disjoint from profile skills (invariant 4: added ∩ skills = ∅).
	newSkills := make(map[int]struct{}, len(skills))
	for _, sk := range skills {
		newSkills[sk.SkillID] = struct{}{}
	}
	added := make([]int, 0, len(s.profile.GapOverrides.Added))
	for _, id := range s.profile.GapOverrides.Added {
		if _, owned := newSkills[id]; !owned {
			added = append(added, id)
		}
	}

	profile.GapOverrides = domain.GapOverrides{Added: added, Removed: removed}

	if err := s.store.Save(profile); err != nil {
		return domain.Profile{}, fmt.Errorf("save profile: %w", err)
	}
	s.profile = cloneProfile(profile)
	return cloneProfile(profile), nil
}

// Gap recomputes and returns the automatic/effective gap views.
func (s *Service) Gap() (GapView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	profileSkills := coveredProfileSkills(s.profile.Skills)

	var targetSkills []int
	if s.profile.Goal != nil {
		targetSkills = append([]int{}, s.profile.Goal.TargetSkills...)
	}
	auto, addedRes, removedRes, effective := domain.Gap(s.tax, targetSkills,
		s.profile.GapOverrides.Added, s.profile.GapOverrides.Removed, profileSkills)

	return GapView{
		Automatic: toSkills(auto),
		Added:     toSkills(addedRes),
		Removed:   toSkills(removedRes),
		Effective: toSkills(effective),
	}, nil
}

// SetOverrides replaces both override sets, validates, normalizes (removal
// wins), persists and returns the resulting gap view.
func (s *Service) SetOverrides(added, removed []int) (GapView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	profileSkills := make(map[int]struct{}, len(s.profile.Skills))
	for _, sk := range s.profile.Skills {
		profileSkills[sk.SkillID] = struct{}{}
	}

	if err := domain.ValidateOverrides(added, removed, profileSkills, s.profile.Goal, s.tax); err != nil {
		return GapView{}, err
	}

	addedNorm, removedNorm := domain.NormalizeOverrides(added, removed)

	profile := cloneProfile(s.profile)
	profile.GapOverrides = domain.GapOverrides{Added: addedNorm, Removed: removedNorm}
	if err := s.store.Save(profile); err != nil {
		return GapView{}, fmt.Errorf("save overrides: %w", err)
	}
	s.profile = profile

	return s.gapLocked()
}

func (s *Service) gapLocked() (GapView, error) {
	var targetSkills []int
	if s.profile.Goal != nil {
		targetSkills = append([]int{}, s.profile.Goal.TargetSkills...)
	}
	profileSkills := coveredProfileSkills(s.profile.Skills)

	auto, addedRes, removedRes, effective := domain.Gap(s.tax, targetSkills,
		s.profile.GapOverrides.Added, s.profile.GapOverrides.Removed, profileSkills)
	return GapView{
		Automatic: toSkills(auto),
		Added:     toSkills(addedRes),
		Removed:   toSkills(removedRes),
		Effective: toSkills(effective),
	}, nil
}

func toSkills(src []*domain.Skill) []domain.Skill {
	out := make([]domain.Skill, len(src))
	for i, s := range src {
		out[i] = *s
	}
	return out
}

// Path returns the derived learning path view from the current state.
func (s *Service) Path() (domain.PathView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pathLocked(), nil
}

func (s *Service) pathLocked() domain.PathView {
	profile := make(map[int]domain.ProfileSkill, len(s.profile.Skills))
	for _, sk := range s.profile.Skills {
		profile[sk.SkillID] = sk
	}

	var targetSkills []int
	if s.profile.Goal != nil {
		targetSkills = append([]int{}, s.profile.Goal.TargetSkills...)
	}
	profileSkills := coveredProfileSkills(s.profile.Skills)

	_, _, _, effective := domain.Gap(s.tax, targetSkills,
		s.profile.GapOverrides.Added, s.profile.GapOverrides.Removed, profileSkills)

	return domain.BuildPath(s.tax, effective, s.profile.Goal,
		s.profile.GapOverrides, profile, s.profile.Progress)
}

func (s *Service) isActiveStepLocked(skillID int) bool {
	var targetSkills []int
	if s.profile.Goal != nil {
		targetSkills = append([]int{}, s.profile.Goal.TargetSkills...)
	}
	profileSkills := coveredProfileSkills(s.profile.Skills)
	_, _, _, effective := domain.Gap(s.tax, targetSkills,
		s.profile.GapOverrides.Added, s.profile.GapOverrides.Removed, profileSkills)

	for _, sk := range effective {
		if sk.ID == skillID {
			return true
		}
	}
	return false
}

// coveredProfileSkills returns the profile skill IDs that already satisfy gap
// requirements. Covered = profile skills at Intermediate/Advanced only.
// Beginner skills are partial: they stay out of the covered set so they enter
// the automatic/effective gap and Learning Path when they are a target or a
// prerequisite of one.
func coveredProfileSkills(skills []domain.ProfileSkill) map[int]struct{} {
	covered := make(map[int]struct{}, len(skills))
	for _, sk := range skills {
		if sk.Level != domain.Intermediate && sk.Level != domain.Advanced {
			continue
		}
		covered[sk.SkillID] = struct{}{}
	}
	return covered
}

// UpdateStep sets completion/note for an active step, persists, and returns
// the recomputed path view. A nil note preserves the existing note; an
// explicit empty ("") clears it.
func (s *Service) UpdateStep(skillID int, completed bool, note *string) (domain.PathView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.profile.Goal == nil {
		return domain.PathView{}, domain.ValidationError{
			Code:    "goal_required",
			Field:   "goal",
			Message: "a goal is required to update step progress",
		}
	}

	if !s.isActiveStepLocked(skillID) {
		return domain.PathView{}, domain.ValidationError{
			Code:    "step_not_found",
			Field:   "skillId",
			Message: fmt.Sprintf("skill id %d is not an active path step", skillID),
		}
	}

	// Only an explicitly provided note is trimmed, validated and stored.
	// A nil note leaves existing.Note untouched.
	var noteText string
	if note != nil {
		noteText = strings.TrimSpace(*note)
		if utf8.RuneCountInString(noteText) > domain.MaxNoteRunes {
			return domain.PathView{}, domain.ValidationError{
				Code:    "invalid_note",
				Field:   "note",
				Message: "note must be at most 280 runes",
			}
		}
	}

	progress := cloneProgress(s.profile.Progress)
	existing := progress[skillID]
	if note != nil {
		existing.Note = noteText
	}
	existing.Completed = completed
	if !completed && existing.Note == "" && len(existing.Notes) == 0 {
		// Unmark with no note and no timeline entries: drop the entry entirely.
		delete(progress, skillID)
	} else {
		progress[skillID] = existing
	}

	profile := cloneProfile(s.profile)
	profile.Progress = progress
	if err := s.store.Save(profile); err != nil {
		return domain.PathView{}, fmt.Errorf("save step progress: %w", err)
	}
	s.profile = profile

	return s.pathLocked(), nil
}

// AddStepNote prepends a timestamped study note to an active step's timeline,
// updates its latest note summary, persists atomically, and returns the
// recomputed path view.
func (s *Service) AddStepNote(skillID int, text string) (domain.PathView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.profile.Goal == nil {
		return domain.PathView{}, domain.ValidationError{
			Code:    "goal_required",
			Field:   "goal",
			Message: "a goal is required to add step notes",
		}
	}

	if !s.isActiveStepLocked(skillID) {
		return domain.PathView{}, domain.ValidationError{
			Code:    "step_not_found",
			Field:   "skillId",
			Message: fmt.Sprintf("skill id %d is not an active path step", skillID),
		}
	}

	text = strings.TrimSpace(text)
	if text == "" {
		return domain.PathView{}, domain.ValidationError{
			Code:    "invalid_note",
			Field:   "text",
			Message: "note must not be blank",
		}
	}
	if utf8.RuneCountInString(text) > domain.MaxNoteRunes {
		return domain.PathView{}, domain.ValidationError{
			Code:    "invalid_note",
			Field:   "text",
			Message: "note must be at most 280 runes",
		}
	}

	progress := cloneProgress(s.profile.Progress)
	prog := progress[skillID]
	if len(prog.Notes) >= domain.MaxStepNotes {
		return domain.PathView{}, domain.ValidationError{
			Code:    "invalid_note",
			Field:   "text",
			Message: fmt.Sprintf("note limit reached (%d per step)", domain.MaxStepNotes),
		}
	}

	entry := domain.StepNote{
		Text:      text,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	prog.Notes = append([]domain.StepNote{entry}, prog.Notes...)
	prog.Note = text
	progress[skillID] = prog

	profile := cloneProfile(s.profile)
	profile.Progress = progress
	if err := s.store.Save(profile); err != nil {
		return domain.PathView{}, fmt.Errorf("save step note: %w", err)
	}
	s.profile = profile

	return s.pathLocked(), nil
}

// PromoteStep graduates a completed active path step into the profile at
// Intermediate. If the skill is already owned at Beginner it is upgraded
// (preserving Years and Note); otherwise it is appended at Intermediate. The
// skill id is removed from both gap override sets, and the profile is
// persisted before returning a consistent profile + gap + path snapshot.
func (s *Service) PromoteStep(skillID int) (PromoteView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.profile.Goal == nil {
		return PromoteView{}, domain.ValidationError{
			Code:    "goal_required",
			Field:   "goal",
			Message: "a goal is required to promote a skill",
		}
	}

	// A profile skill at Intermediate/Advanced is always covered for gap
	// purposes (see coveredProfileSkills), so it can never be an effective-gap
	// step. Checking the profile level before the step guards keeps this branch
	// reachable and encodes the invariant that promotion never downgrades or
	// duplicates, independently of whether the skill is still on the path.
	profile := cloneProfile(s.profile)
	idx := -1
	for i := range profile.Skills {
		if profile.Skills[i].SkillID != skillID {
			continue
		}
		idx = i
		if profile.Skills[i].Level == domain.Intermediate || profile.Skills[i].Level == domain.Advanced {
			return PromoteView{}, domain.ValidationError{
				Code:    "already_promoted",
				Field:   "skillId",
				Message: "skill is already Intermediate or Advanced in the profile",
			}
		}
		break
	}

	if !s.isActiveStepLocked(skillID) {
		return PromoteView{}, domain.ValidationError{
			Code:    "step_not_found",
			Field:   "skillId",
			Message: fmt.Sprintf("skill id %d is not an active path step", skillID),
		}
	}

	prog, ok := s.profile.Progress[skillID]
	if !ok || !prog.Completed {
		return PromoteView{}, domain.ValidationError{
			Code:    "step_not_completed",
			Field:   "skillId",
			Message: "only completed steps can be promoted",
		}
	}

	if idx >= 0 {
		// Upgrade the owned Beginner skill, preserving Years and Note.
		profile.Skills[idx].Level = domain.Intermediate
	} else {
		profile.Skills = append(profile.Skills, domain.ProfileSkill{
			SkillID: skillID,
			Level:   domain.Intermediate,
			Years:   0,
			Note:    "",
		})
	}

	profile.GapOverrides = domain.GapOverrides{
		Added:   withoutID(profile.GapOverrides.Added, skillID),
		Removed: withoutID(profile.GapOverrides.Removed, skillID),
	}

	if err := domain.ValidateProfile(profile, s.tax); err != nil {
		return PromoteView{}, err
	}

	if err := s.store.Save(profile); err != nil {
		return PromoteView{}, fmt.Errorf("save promoted skill: %w", err)
	}
	s.profile = cloneProfile(profile)

	gap, gerr := s.gapLocked()
	if gerr != nil {
		return PromoteView{}, gerr
	}
	return PromoteView{
		Profile: cloneProfile(s.profile),
		Gap:     gap,
		Path:    s.pathLocked(),
	}, nil
}

// withoutID returns a copy of ids with id removed; the result is never nil.
func withoutID(ids []int, id int) []int {
	out := make([]int, 0, len(ids))
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}
