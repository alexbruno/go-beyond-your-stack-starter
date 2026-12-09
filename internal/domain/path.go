package domain

import (
	"sort"
	"strings"
)

// StepRole classifies a path step's relationship to the goal.
type StepRole string

const (
	RoleTarget       StepRole = "target"
	RoleManual       StepRole = "manual"
	RolePrerequisite StepRole = "prerequisite"
)

// StudyFocus describes the proficiency-aware study context for a step.
type StudyFocus string

const (
	FocusFoundation StudyFocus = "foundation"
	FocusBuild      StudyFocus = "build"
)

// PathState describes where the path currently stands.
type PathState string

const (
	StateNoGoal     PathState = "no_goal"
	StateEmptyGap   PathState = "empty_gap"
	StateInProgress PathState = "in_progress"
	StateComplete   PathState = "complete"
)

// OwnedPrerequisite is an ancestor the user already owns, with its level.
type OwnedPrerequisite struct {
	Skill Skill       `json:"skill"`
	Level Proficiency `json:"level"`
}

// PathStep is one step in the derived learning path.
type PathStep struct {
	Skill                Skill               `json:"skill"`
	Path                 []string            `json:"path"` // root -> leaf names
	Role                 StepRole            `json:"role"`
	Completed            bool                `json:"completed"`
	Note                 string              `json:"note"`
	Notes                []StepNote          `json:"notes"`
	StudyFocus           StudyFocus          `json:"studyFocus"`
	PendingPrerequisites []Skill             `json:"pendingPrerequisites"`
	ContextPrerequisites []Skill             `json:"contextPrerequisites"`
	OwnedPrerequisites   []OwnedPrerequisite `json:"ownedPrerequisites"`
}

// PathView is the full derived path, progress, next step, counts, and state.
type PathView struct {
	State          PathState  `json:"state"`
	Steps          []PathStep `json:"steps"`
	CompletedCount int        `json:"completedCount"`
	TotalCount     int        `json:"totalCount"`
	Percent        int        `json:"percent"`
	NextStepID     *int       `json:"nextStepId"` // null when none
}

// BuildPath derives a PathView from the effective gap, taxonomy, goal,
// overrides, profile skills, and progress. It is pure: nothing is persisted
// and no path is materialized. One step per effective-gap skill, ordered by
// depth asc, case-insensitive name asc, ID asc (topological for the taxonomy
// forest). See SPEC §8.
func BuildPath(tax *Taxonomy, gap []*Skill, goal *Goal, overrides GapOverrides,
	profile map[int]ProfileSkill, progress map[int]StepProgress) PathView {

	view := PathView{
		Steps: []PathStep{},
	}

	if goal == nil {
		view.State = StateNoGoal
		return view
	}

	if len(gap) == 0 {
		view.State = StateEmptyGap
		return view
	}

	// Index lookups for O(1) checks.
	targetSet := make(map[int]struct{}, len(goal.TargetSkills))
	for _, id := range goal.TargetSkills {
		targetSet[id] = struct{}{}
	}
	addedSet := make(map[int]struct{}, len(overrides.Added))
	for _, id := range overrides.Added {
		addedSet[id] = struct{}{}
	}
	removedSet := make(map[int]struct{}, len(overrides.Removed))
	for _, id := range overrides.Removed {
		removedSet[id] = struct{}{}
	}

	// Depth cache for ordering.
	depth := make(map[int]int, len(gap))
	// Active step IDs: ancestors not in this set are out-of-path context (A6/D8).
	activeSet := make(map[int]struct{}, len(gap))
	for _, s := range gap {
		if d, ok := tax.Depth(s.ID); ok {
			depth[s.ID] = d
		}
		activeSet[s.ID] = struct{}{}
	}

	// Build one step per gap skill.
	steps := make([]PathStep, 0, len(gap))
	for _, s := range gap {
		step := PathStep{Skill: *s}
		if p, ok := tax.Path(s.ID); ok {
			step.Path = p
		}

		// Role: target > manual > prerequisite.
		if _, isTarget := targetSet[s.ID]; isTarget {
			step.Role = RoleTarget
		} else if _, isManual := addedSet[s.ID]; isManual {
			step.Role = RoleManual
		} else {
			step.Role = RolePrerequisite
		}

		// Progress.
		step.Notes = []StepNote{}
		if prog, ok := progress[s.ID]; ok {
			step.Completed = prog.Completed
			step.Note = prog.Note
			if len(prog.Notes) > 0 {
				step.Notes = make([]StepNote, len(prog.Notes))
				copy(step.Notes, prog.Notes)
			} else if prog.Note != "" {
				step.Notes = []StepNote{{Text: prog.Note}}
			}
		}

		// Ancestor context (SPEC §8.3 / D8 / A6).
		ancestors, _ := tax.Ancestors(s.ID)
		owned := []OwnedPrerequisite{}
		pending := []Skill{}
		context := []Skill{}
		for _, a := range ancestors {
			if prof, ownedSkill := profile[a.ID]; ownedSkill {
				// Only Intermediate/Advanced ownership covers a prerequisite.
				// A Beginner ancestor is partial: fall through so it enters
				// pending (active step) or context instead of being treated as owned.
				if prof.Level == Intermediate || prof.Level == Advanced {
					owned = append(owned, OwnedPrerequisite{Skill: *a, Level: prof.Level})
					continue
				}
			}
			if prog, done := progress[a.ID]; done && prog.Completed {
				continue // completed ancestor is satisfied
			}
			if _, waived := removedSet[a.ID]; waived {
				continue // removed ancestor is waived (A1)
			}
			if _, active := activeSet[a.ID]; active {
				pending = append(pending, *a) // blocking ancestor within the path
			} else {
				context = append(context, *a) // non-blocking out-of-path context (A6/D8)
			}
		}
		// Sort prerequisite context deterministically (depth, name, ID).
		sort.Slice(owned, func(i, j int) bool {
			return lessOwned(owned[i], owned[j], tax)
		})
		sort.Slice(pending, func(i, j int) bool {
			return lessSkill(pending[i], pending[j], tax)
		})
		sort.Slice(context, func(i, j int) bool {
			return lessSkill(context[i], context[j], tax)
		})
		step.OwnedPrerequisites = owned
		step.PendingPrerequisites = pending
		step.ContextPrerequisites = context

		// Study focus: foundation if a pending or context prerequisite exists,
		// else build. (Owned prerequisites are Intermediate/Advanced only:
		// Beginner ancestors fall through to pending/context above.)
		focus := FocusBuild
		if len(pending) > 0 || len(context) > 0 {
			focus = FocusFoundation
		}
		step.StudyFocus = focus

		steps = append(steps, step)
	}

	// Order: depth asc, case-insensitive name asc, ID asc.
	sort.Slice(steps, func(i, j int) bool {
		di := depth[steps[i].Skill.ID]
		dj := depth[steps[j].Skill.ID]
		if di != dj {
			return di < dj
		}
		ni := strings.ToLower(steps[i].Skill.Name)
		nj := strings.ToLower(steps[j].Skill.Name)
		if ni != nj {
			return ni < nj
		}
		return steps[i].Skill.ID < steps[j].Skill.ID
	})

	view.Steps = steps

	// Counts and percent.
	completedCount := 0
	for _, step := range steps {
		if step.Completed {
			completedCount++
		}
	}
	view.CompletedCount = completedCount
	view.TotalCount = len(steps)
	if view.TotalCount == 0 {
		view.Percent = 0
	} else {
		view.Percent = completedCount * 100 / view.TotalCount
	}

	// Next step: first incomplete step whose every ancestor is satisfied.
	nextID := nextStepID(steps, tax, profile, progress, removedSet, activeSet)
	view.NextStepID = nextID

	// State.
	switch {
	case view.TotalCount == 0:
		view.State = StateEmptyGap
	case completedCount == view.TotalCount:
		view.State = StateComplete
	default:
		view.State = StateInProgress
	}

	return view
}

// ancestorSatisfied reports whether an ancestor is satisfied per A1/A6: owned
// in the profile, marked completed, explicitly removed from the gap, or not an
// active path step (out-of-path context).
func ancestorSatisfied(ancestorID int, profile map[int]ProfileSkill, progress map[int]StepProgress, removedSet map[int]struct{}, activeSet map[int]struct{}) bool {
	if _, owned := profile[ancestorID]; owned {
		return true
	}
	if prog, done := progress[ancestorID]; done && prog.Completed {
		return true
	}
	if _, waived := removedSet[ancestorID]; waived {
		return true
	}
	if _, active := activeSet[ancestorID]; !active {
		return true // out-of-path context is not a blocker (A6/D8)
	}
	return false
}

func skillDepth(id int, tax *Taxonomy) int {
	if d, ok := tax.Depth(id); ok {
		return d
	}
	return 0
}

func lessSkill(a, b Skill, tax *Taxonomy) bool {
	da := skillDepth(a.ID, tax)
	db := skillDepth(b.ID, tax)
	if da != db {
		return da < db
	}
	na := strings.ToLower(a.Name)
	nb := strings.ToLower(b.Name)
	if na != nb {
		return na < nb
	}
	return a.ID < b.ID
}

func lessOwned(a, b OwnedPrerequisite, tax *Taxonomy) bool {
	da := skillDepth(a.Skill.ID, tax)
	db := skillDepth(b.Skill.ID, tax)
	if da != db {
		return da < db
	}
	na := strings.ToLower(a.Skill.Name)
	nb := strings.ToLower(b.Skill.Name)
	if na != nb {
		return na < nb
	}
	return a.Skill.ID < b.Skill.ID
}

// nextStepID returns the id of the first incomplete step whose every ancestor
// is satisfied (owned, completed, removed/waived, or out-of-path context), or
// nil.
func nextStepID(steps []PathStep, tax *Taxonomy, profile map[int]ProfileSkill, progress map[int]StepProgress, removedSet map[int]struct{}, activeSet map[int]struct{}) *int {
	for i := range steps {
		step := &steps[i]
		if step.Completed {
			continue
		}
		ancestors, _ := tax.Ancestors(step.Skill.ID)
		allSatisfied := true
		for _, a := range ancestors {
			if !ancestorSatisfied(a.ID, profile, progress, removedSet, activeSet) {
				allSatisfied = false
				break
			}
		}
		if allSatisfied {
			return &step.Skill.ID
		}
	}
	return nil
}
