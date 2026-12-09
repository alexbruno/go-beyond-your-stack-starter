package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	// MaxNoteRunes is the maximum length in runes for a skill note.
	MaxNoteRunes = 280
	// maxDescriptionRunes is the internal maximum description length in runes.
	maxDescriptionRunes = 200
	// MaxGoalDescriptionRunes is the maximum description length in runes for a
	// goal. Exported so callers outside the domain package can validate goal text.
	MaxGoalDescriptionRunes = maxDescriptionRunes
	// MaxYears is the inclusive upper bound for a skill's years of experience.
	MaxYears = 80
	// MaxStepNotes is the maximum number of timeline notes per step.
	MaxStepNotes = 200
)

// ValidGoalType reports whether t is a known goal type.
func ValidGoalType(t GoalType) bool {
	_, ok := validGoalTypes[t]
	return ok
}

// ValidationError is a typed error carrying a machine-readable code and
// optional field name, safe to surface to end users.
type ValidationError struct {
	Code    string
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// IsValidationError reports whether err is (or wraps) a ValidationError.
func IsValidationError(err error) bool {
	_, ok := AsValidationError(err)
	return ok
}

// AsValidationError reports whether err is (or wraps) a ValidationError and
// returns it. Uses errors.As so wrapped validation errors are recognized.
func AsValidationError(err error) (ValidationError, bool) {
	var ve ValidationError
	if errors.As(err, &ve) {
		return ve, true
	}
	return ValidationError{}, false
}

func invalidf(code, field, format string, args ...any) ValidationError {
	return ValidationError{Code: code, Field: field, Message: fmt.Sprintf(format, args...)}
}

// validLevels is the set of allowed proficiency levels.
var validLevels = map[Proficiency]struct{}{
	Beginner:     {},
	Intermediate: {},
	Advanced:     {},
}

// validGoalTypes is the set of allowed goal types.
var validGoalTypes = map[GoalType]struct{}{
	RoleType:     {},
	ProjectType:  {},
	NewStackType: {},
}

// ValidateProfile validates a full profile against the taxonomy and invariants.
func ValidateProfile(p Profile, tax *Taxonomy) error {
	skillSeen := make(map[int]struct{}, len(p.Skills))
	for i, s := range p.Skills {
		field := fmt.Sprintf("skills[%d]", i)
		if tax.SkillByID(s.SkillID) == nil {
			return invalidf("unknown_skill", field+".skillId", "skill id %d is not in the taxonomy", s.SkillID)
		}
		if _, ok := skillSeen[s.SkillID]; ok {
			return invalidf("duplicate_skill", field+".skillId", "skill id %d appears more than once", s.SkillID)
		}
		skillSeen[s.SkillID] = struct{}{}
		if _, ok := validLevels[s.Level]; !ok {
			return invalidf("invalid_level", field+".level", "level must be Beginner, Intermediate or Advanced")
		}
		if s.Years < 0 {
			return invalidf("invalid_years", field+".years", "years must be an integer greater than or equal to 0")
		}
		if s.Years > MaxYears {
			return invalidf("invalid_years", field+".years", "years must be between 0 and %d", MaxYears)
		}
		if utf8.RuneCountInString(s.Note) > MaxNoteRunes {
			return invalidf("invalid_note", field+".note", "note must be at most %d runes", MaxNoteRunes)
		}
	}

	if p.Goal != nil {
		if err := ValidateGoal(*p.Goal, tax); err != nil {
			return err
		}
	}
	return nil
}

// ValidateGoal validates a goal against the taxonomy.
func ValidateGoal(g Goal, tax *Taxonomy) error {
	if _, ok := validGoalTypes[g.Type]; !ok {
		return invalidf("invalid_goal_type", "goal.type", "type must be role, project or new_stack")
	}
	desc := strings.TrimSpace(g.Description)
	if desc == "" {
		return invalidf("invalid_goal_description", "goal.description", "description must not be blank")
	}
	if utf8.RuneCountInString(desc) > maxDescriptionRunes {
		return invalidf("invalid_goal_description", "goal.description", "description must be at most %d runes", maxDescriptionRunes)
	}
	if len(g.TargetSkills) == 0 {
		return invalidf("invalid_goal_targets", "goal.targetSkills", "a goal must have at least one target skill")
	}
	targetSeen := make(map[int]struct{}, len(g.TargetSkills))
	for _, id := range g.TargetSkills {
		if tax.SkillByID(id) == nil {
			return invalidf("unknown_skill", "goal.targetSkills", "skill id %d is not in the taxonomy", id)
		}
		if _, ok := targetSeen[id]; ok {
			return invalidf("duplicate_target_skill", "goal.targetSkills", "target skill id %d appears more than once", id)
		}
		targetSeen[id] = struct{}{}
	}
	return nil
}

// ValidateOverrides validates manual gap overrides per SPEC §9 and §7.
func ValidateOverrides(added, removed []int, profileSkills map[int]struct{}, goal *Goal, tax *Taxonomy) error {
	if goal == nil {
		return ValidationError{Code: "goal_required", Field: "gapOverrides", Message: "gap editing requires a goal to be set"}
	}

	for _, list := range []struct {
		name string
		ids  []int
	}{
		{name: "added", ids: added},
		{name: "removed", ids: removed},
	} {
		seen := make(map[int]struct{}, len(list.ids))
		for _, id := range list.ids {
			if tax.SkillByID(id) == nil {
				return invalidf("unknown_skill", "gapOverrides."+list.name, "skill id %d is not in the taxonomy", id)
			}
			if _, ok := seen[id]; ok {
				return invalidf("duplicate_override_skill", "gapOverrides."+list.name, "override skill id %d appears more than once in %s", id, list.name)
			}
			seen[id] = struct{}{}
		}
	}

	// added must not contain a skill already in the profile.
	for _, id := range added {
		if _, ok := profileSkills[id]; ok {
			return invalidf("skill_already_in_profile", "gapOverrides.added", "skill id %d is already in the profile", id)
		}
	}

	return nil
}

// NormalizeOverrides deduplicates and disjoints the override sets per SPEC §7
// (removal wins conflicts) and returns normalized slices (never nil).
func NormalizeOverrides(added, removed []int) ([]int, []int) {
	addedSet := make(map[int]struct{}, len(added))
	for _, id := range added {
		addedSet[id] = struct{}{}
	}
	removedSet := make(map[int]struct{}, len(removed))
	for _, id := range removed {
		removedSet[id] = struct{}{}
	}
	// Removal wins: remove any id present in both.
	for id := range removedSet {
		delete(addedSet, id)
	}
	outAdded := make([]int, 0, len(addedSet))
	for id := range addedSet {
		outAdded = append(outAdded, id)
	}
	sort.Ints(outAdded)
	outRemoved := make([]int, 0, len(removedSet))
	for id := range removedSet {
		outRemoved = append(outRemoved, id)
	}
	sort.Ints(outRemoved)
	return outAdded, outRemoved
}
