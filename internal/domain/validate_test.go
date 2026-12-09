package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func mustTax(t *testing.T) *Taxonomy {
	t.Helper()
	tax, err := LoadTaxonomyFromJSON(`[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33},
		{"id": 92, "name": "SQL", "parent_id": null},
		{"id": 14, "name": "PostgreSQL", "parent_id": 92},
		{"id": 52, "name": "Golang", "parent_id": null}
	]`)
	if err != nil {
		t.Fatal(err)
	}
	return tax
}

// LoadTaxonomyFromJSON loads a taxonomy from JSON text for tests.
func LoadTaxonomyFromJSON(data string) (*Taxonomy, error) {
	var raw []taxonomySkill
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		return nil, err
	}
	byID := make(map[int]*Skill, len(raw))
	nodes := make([]*Skill, 0, len(raw))
	for i := range raw {
		src := &raw[i]
		s := &Skill{ID: src.ID, Name: src.Name, ParentID: src.ParentID}
		nodes = append(nodes, s)
		byID[s.ID] = s
	}
	return &Taxonomy{byID: byID, skills: nodes}, nil
}

func TestValidateProfileZeroSkillsValid(t *testing.T) {
	tax := mustTax(t)
	p := Profile{Skills: []ProfileSkill{}, Goal: nil, GapOverrides: GapOverrides{Added: []int{}, Removed: []int{}}}
	if err := ValidateProfile(p, tax); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}

func TestValidateProfileUnknownSkill(t *testing.T) {
	tax := mustTax(t)
	p := Profile{Skills: []ProfileSkill{{SkillID: 999, Level: Beginner, Years: 1}}, Goal: nil}
	err := ValidateProfile(p, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "unknown_skill" {
		t.Fatalf("expected unknown_skill, got %v", err)
	}
}

func TestValidateProfileDuplicateSkill(t *testing.T) {
	tax := mustTax(t)
	p := Profile{Skills: []ProfileSkill{
		{SkillID: 7, Level: Beginner, Years: 1},
		{SkillID: 7, Level: Intermediate, Years: 2},
	}, Goal: nil}
	err := ValidateProfile(p, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "duplicate_skill" {
		t.Fatalf("expected duplicate_skill, got %v", err)
	}
}

func TestValidateProfileInvalidLevel(t *testing.T) {
	tax := mustTax(t)
	p := Profile{Skills: []ProfileSkill{{SkillID: 7, Level: "Expert", Years: 1}}, Goal: nil}
	err := ValidateProfile(p, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "invalid_level" {
		t.Fatalf("expected invalid_level, got %v", err)
	}
}

func TestValidateProfileNegativeYears(t *testing.T) {
	tax := mustTax(t)
	p := Profile{Skills: []ProfileSkill{{SkillID: 7, Level: Beginner, Years: -1}}, Goal: nil}
	err := ValidateProfile(p, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "invalid_years" {
		t.Fatalf("expected invalid_years, got %v", err)
	}
}

func TestValidateProfileYearsUpperBound(t *testing.T) {
	tax := mustTax(t)

	// Exactly MaxYears is accepted.
	p := Profile{Skills: []ProfileSkill{{SkillID: 7, Level: Beginner, Years: MaxYears}}, Goal: nil}
	if err := ValidateProfile(p, tax); err != nil {
		t.Fatalf("expected valid at MaxYears (%d), got %v", MaxYears, err)
	}

	// MaxYears+1 is rejected.
	p = Profile{Skills: []ProfileSkill{{SkillID: 7, Level: Beginner, Years: MaxYears + 1}}, Goal: nil}
	err := ValidateProfile(p, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "invalid_years" {
		t.Fatalf("expected invalid_years for %d years, got %v", MaxYears+1, err)
	}
	ve, _ := AsValidationError(err)
	if ve.Message != "years must be between 0 and 80" {
		t.Fatalf("expected message 'years must be between 0 and 80', got %q", ve.Message)
	}
}

func TestValidateProfileLongNote(t *testing.T) {
	tax := mustTax(t)
	p := Profile{Skills: []ProfileSkill{{SkillID: 7, Level: Beginner, Years: 1, Note: strings.Repeat("a", 281)}}, Goal: nil}
	err := ValidateProfile(p, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "invalid_note" {
		t.Fatalf("expected invalid_note, got %v", err)
	}
}

func TestValidateGoalValid(t *testing.T) {
	tax := mustTax(t)
	g := Goal{Type: RoleType, Description: "Go backend", TargetSkills: []int{52}}
	if err := ValidateGoal(g, tax); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}

func TestValidateGoalInvalidType(t *testing.T) {
	tax := mustTax(t)
	g := Goal{Type: "boss", Description: "x", TargetSkills: []int{52}}
	err := ValidateGoal(g, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "invalid_goal_type" {
		t.Fatalf("expected invalid_goal_type, got %v", err)
	}
}

func TestValidateGoalBlankDescription(t *testing.T) {
	tax := mustTax(t)
	g := Goal{Type: RoleType, Description: "   ", TargetSkills: []int{52}}
	err := ValidateGoal(g, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "invalid_goal_description" {
		t.Fatalf("expected invalid_goal_description, got %v", err)
	}
}

func TestValidateGoalLongDescription(t *testing.T) {
	tax := mustTax(t)
	g := Goal{Type: RoleType, Description: strings.Repeat("a", 201), TargetSkills: []int{52}}
	err := ValidateGoal(g, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "invalid_goal_description" {
		t.Fatalf("expected invalid_goal_description, got %v", err)
	}
}

func TestValidateGoalZeroTargets(t *testing.T) {
	tax := mustTax(t)
	g := Goal{Type: RoleType, Description: "Go backend", TargetSkills: []int{}}
	err := ValidateGoal(g, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "invalid_goal_targets" {
		t.Fatalf("expected invalid_goal_targets, got %v", err)
	}
}

func TestValidateGoalUnknownTarget(t *testing.T) {
	tax := mustTax(t)
	g := Goal{Type: RoleType, Description: "Go backend", TargetSkills: []int{999}}
	err := ValidateGoal(g, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "unknown_skill" {
		t.Fatalf("expected unknown_skill, got %v", err)
	}
}

func TestValidateGoalDuplicateTarget(t *testing.T) {
	tax := mustTax(t)
	g := Goal{Type: RoleType, Description: "Go backend", TargetSkills: []int{52, 52}}
	err := ValidateGoal(g, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "duplicate_target_skill" {
		t.Fatalf("expected duplicate_target_skill, got %v", err)
	}
}

func TestValidateOverridesGoalRequired(t *testing.T) {
	tax := mustTax(t)
	err := ValidateOverrides([]int{52}, nil, map[int]struct{}{}, nil, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "goal_required" {
		t.Fatalf("expected goal_required, got %v", err)
	}
}

func TestValidateOverridesDuplicateAdded(t *testing.T) {
	tax := mustTax(t)
	g := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{52}}
	err := ValidateOverrides([]int{52, 52}, nil, map[int]struct{}{}, g, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "duplicate_override_skill" {
		t.Fatalf("expected duplicate_override_skill, got %v", err)
	}
}

func TestValidateOverridesAddedOwned(t *testing.T) {
	tax := mustTax(t)
	g := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{52}}
	profileSkills := map[int]struct{}{7: {}}
	err := ValidateOverrides([]int{7}, nil, profileSkills, g, tax)
	if !IsValidationError(err) || err.(ValidationError).Code != "skill_already_in_profile" {
		t.Fatalf("expected skill_already_in_profile, got %v", err)
	}
}

func TestNormalizeOverridesRemovalWins(t *testing.T) {
	added, removed := NormalizeOverrides([]int{1, 2, 3}, []int{2, 4})
	if !reflect.DeepEqual(added, []int{1, 3}) {
		t.Fatalf("added = %v", added)
	}
	if !reflect.DeepEqual(removed, []int{2, 4}) {
		t.Fatalf("removed = %v", removed)
	}
}

func TestNormalizeOverridesEmptyNeverNil(t *testing.T) {
	added, removed := NormalizeOverrides(nil, nil)
	if added == nil || removed == nil {
		t.Fatalf("expected non-nil empty slices, got %v %v", added, removed)
	}
}
