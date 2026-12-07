package domain

import (
	"reflect"
	"testing"
)

// pathTax builds the SPEC §8.7 example taxonomy:
// JavaScript(7) -> Node.js(33) -> Next.js(113)
func pathTax(t *testing.T) *Taxonomy {
	t.Helper()
	tax, err := LoadTaxonomyFromJSON(`[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	if err != nil {
		t.Fatal(err)
	}
	return tax
}

func stepIDs(steps []PathStep) []int {
	out := make([]int, 0, len(steps))
	for _, s := range steps {
		out = append(out, s.Skill.ID)
	}
	return out
}

func TestBuildPathNoGoal(t *testing.T) {
	tax := pathTax(t)
	view := BuildPath(tax, []*Skill{tax.SkillByID(33)}, nil, GapOverrides{},
		map[int]ProfileSkill{}, map[int]StepProgress{})
	if view.State != StateNoGoal {
		t.Fatalf("expected no_goal, got %s", view.State)
	}
	if len(view.Steps) != 0 {
		t.Fatalf("expected no steps without a goal, got %d", len(view.Steps))
	}
	if view.NextStepID != nil {
		t.Fatalf("expected null nextStepId, got %d", *view.NextStepID)
	}
}

func TestBuildPathEmptyGap(t *testing.T) {
	tax := pathTax(t)
	// Goal set but JavaScript is owned, so no effective gap.
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{7: {SkillID: 7, Level: Advanced}}
	view := BuildPath(tax, []*Skill{}, goal, GapOverrides{}, profile, map[int]StepProgress{})
	if view.State != StateEmptyGap {
		t.Fatalf("expected empty_gap, got %s", view.State)
	}
	if len(view.Steps) != 0 {
		t.Fatalf("expected no steps for empty gap, got %d", len(view.Steps))
	}
	if view.Percent != 0 {
		t.Fatalf("expected 0 percent, got %d", view.Percent)
	}
}

func TestBuildPathSpecExample(t *testing.T) {
	tax := pathTax(t)
	// Profile: JavaScript Advanced. Goal target: Next.js (113).
	// Effective gap: Node.js(33), Next.js(113).
	goal := &Goal{Type: RoleType, Description: "Next.js role", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{
		7: {SkillID: 7, Level: Advanced, Years: 5},
	}
	view := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, map[int]StepProgress{})

	if len(view.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d: %v", len(view.Steps), stepIDs(view.Steps))
	}
	// Order: Node.js (depth 1) then Next.js (depth 2).
	if got := stepIDs(view.Steps); !reflect.DeepEqual(got, []int{33, 113}) {
		t.Fatalf("expected order [33, 113], got %v", got)
	}
	// Roles.
	if view.Steps[0].Role != RolePrerequisite {
		t.Fatalf("expected Node.js prerequisite, got %s", view.Steps[0].Role)
	}
	if view.Steps[1].Role != RoleTarget {
		t.Fatalf("expected Next.js target, got %s", view.Steps[1].Role)
	}
	// Study focus: Node.js has owned JavaScript at Advanced -> build.
	if view.Steps[0].StudyFocus != FocusBuild {
		t.Fatalf("expected build focus for Node.js, got %s", view.Steps[0].StudyFocus)
	}
	// Next.js has pending prerequisite Node.js -> foundation.
	if view.Steps[1].StudyFocus != FocusFoundation {
		t.Fatalf("expected foundation focus for Next.js, got %s", view.Steps[1].StudyFocus)
	}
	// Next.js pending prerequisites: Node.js.
	if len(view.Steps[1].PendingPrerequisites) != 1 || view.Steps[1].PendingPrerequisites[0].ID != 33 {
		t.Fatalf("expected pending [33], got %v", view.Steps[1].PendingPrerequisites)
	}
	// Owned prerequisites: Node.js owns JavaScript Advanced.
	if len(view.Steps[0].OwnedPrerequisites) != 1 || view.Steps[0].OwnedPrerequisites[0].Skill.ID != 7 ||
		view.Steps[0].OwnedPrerequisites[0].Level != Advanced {
		t.Fatalf("expected owned [JavaScript Advanced], got %v", view.Steps[0].OwnedPrerequisites)
	}
	// Path labels.
	if !reflect.DeepEqual(view.Steps[0].Path, []string{"JavaScript", "Node.js"}) {
		t.Fatalf("unexpected Node.js path: %v", view.Steps[0].Path)
	}
	if !reflect.DeepEqual(view.Steps[1].Path, []string{"JavaScript", "Node.js", "Next.js"}) {
		t.Fatalf("unexpected Next.js path: %v", view.Steps[1].Path)
	}
	// Next step = Node.js (33).
	if view.NextStepID == nil || *view.NextStepID != 33 {
		t.Fatalf("expected nextStepId 33, got %v", view.NextStepID)
	}
	if view.State != StateInProgress {
		t.Fatalf("expected in_progress, got %s", view.State)
	}
	if view.Percent != 0 {
		t.Fatalf("expected 0 percent, got %d", view.Percent)
	}
}

func TestBuildPathNextStepAfterCompletion(t *testing.T) {
	tax := pathTax(t)
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{7: {SkillID: 7, Level: Advanced}}

	// Complete Node.js (33).
	progress := map[int]StepProgress{33: {Completed: true, Note: "done"}}
	view := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, progress)

	if view.NextStepID == nil || *view.NextStepID != 113 {
		t.Fatalf("expected nextStepId 113 after completing 33, got %v", view.NextStepID)
	}
	if view.Percent != 50 {
		t.Fatalf("expected 50 percent, got %d", view.Percent)
	}
	if view.CompletedCount != 1 || view.TotalCount != 2 {
		t.Fatalf("expected completed 1/2, got %d/%d", view.CompletedCount, view.TotalCount)
	}
	// Next.js now reports Node.js as completed (not pending).
	if len(view.Steps[1].PendingPrerequisites) != 0 {
		t.Fatalf("expected no pending prerequisites after completing Node.js, got %v", view.Steps[1].PendingPrerequisites)
	}
}

func TestBuildPathComplete100Percent(t *testing.T) {
	tax := pathTax(t)
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{7: {SkillID: 7, Level: Advanced}}
	progress := map[int]StepProgress{
		33:  {Completed: true},
		113: {Completed: true},
	}
	view := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, progress)

	if view.State != StateComplete {
		t.Fatalf("expected complete, got %s", view.State)
	}
	if view.Percent != 100 {
		t.Fatalf("expected 100 percent, got %d", view.Percent)
	}
	if view.NextStepID != nil {
		t.Fatalf("expected null nextStepId at 100%%, got %d", *view.NextStepID)
	}
}

func TestBuildPathPercentFloor(t *testing.T) {
	tax := pathTax(t)
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{}
	// 3 steps, 1 completed => floor(100/3) = 33.
	progress := map[int]StepProgress{33: {Completed: true}}
	view := BuildPath(tax, []*Skill{tax.SkillByID(7), tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, progress)
	if view.Percent != 33 {
		t.Fatalf("expected 33 percent (floor), got %d", view.Percent)
	}
}

func TestBuildPathRolesTargetWinsOverManual(t *testing.T) {
	tax := pathTax(t)
	// 113 is both a target and manually added -> target wins.
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{}
	overrides := GapOverrides{Added: []int{113}}
	view := BuildPath(tax, []*Skill{tax.SkillByID(113)},
		goal, overrides, profile, map[int]StepProgress{})
	if len(view.Steps) != 1 || view.Steps[0].Role != RoleTarget {
		t.Fatalf("expected target role (wins over manual), got %s", view.Steps[0].Role)
	}
}

func TestBuildPathManualRole(t *testing.T) {
	tax := pathTax(t)
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{}
	// 33 is manually added (not a target) -> manual role.
	view := BuildPath(tax, []*Skill{tax.SkillByID(33)},
		goal, GapOverrides{Added: []int{33}}, profile, map[int]StepProgress{})
	if len(view.Steps) != 1 || view.Steps[0].Role != RoleManual {
		t.Fatalf("expected manual role, got %s", view.Steps[0].Role)
	}
}

func TestBuildPathAncestorBeforeDescendant(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 1, "name": "A", "parent_id": null},
		{"id": 2, "name": "B", "parent_id": 1},
		{"id": 3, "name": "C", "parent_id": 2}
	]`)
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{3}}
	view := BuildPath(tax, []*Skill{tax.SkillByID(1), tax.SkillByID(2), tax.SkillByID(3)},
		goal, GapOverrides{}, map[int]ProfileSkill{}, map[int]StepProgress{})
	got := stepIDs(view.Steps)
	if !reflect.DeepEqual(got, []int{1, 2, 3}) {
		t.Fatalf("expected ancestor-before-descendant [1,2,3], got %v", got)
	}
}

func TestBuildPathRemovedAncestorWaived(t *testing.T) {
	tax := pathTax(t)
	// JavaScript(7) removed from gap -> waived. Node.js(33)'s ancestor is
	// removed, so it does not block Node.js. Goal target Next.js(113).
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{}
	overrides := GapOverrides{Removed: []int{7}}
	// Effective gap: 33, 113 (7 removed). 33's ancestor 7 is removed/waived.
	view := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, overrides, profile, map[int]StepProgress{})

	// Node.js should be the next step even though its ancestor JavaScript is
	// neither owned nor completed, because it is removed (waived).
	if view.NextStepID == nil || *view.NextStepID != 33 {
		t.Fatalf("expected nextStepId 33 (removed ancestor waived), got %v", view.NextStepID)
	}
	// Node.js has no pending prerequisites (7 is waived).
	if len(view.Steps[0].PendingPrerequisites) != 0 {
		t.Fatalf("expected no pending prereqs for Node.js (7 removed), got %v", view.Steps[0].PendingPrerequisites)
	}
}

func TestBuildPathOutOfOrderCompletionReportsPending(t *testing.T) {
	tax := pathTax(t)
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{7: {SkillID: 7, Level: Advanced}}
	// Complete Next.js(113) out of order; Node.js(33) still incomplete.
	progress := map[int]StepProgress{113: {Completed: true}}
	view := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, progress)

	// Next.js reports pending prerequisite Node.js (non-blocking warning).
	if len(view.Steps[1].PendingPrerequisites) != 1 || view.Steps[1].PendingPrerequisites[0].ID != 33 {
		t.Fatalf("expected Next.js pending [33], got %v", view.Steps[1].PendingPrerequisites)
	}
	// Next step is still Node.js (33) - first incomplete with satisfied ancestors.
	if view.NextStepID == nil || *view.NextStepID != 33 {
		t.Fatalf("expected nextStepId 33, got %v", view.NextStepID)
	}
}

func TestBuildPathDeterministic(t *testing.T) {
	tax := pathTax(t)
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{7: {SkillID: 7, Level: Beginner}}
	progress := map[int]StepProgress{33: {Completed: true, Note: "x"}}

	a := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, progress)
	b := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, progress)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("BuildPath is not deterministic:\n a=%+v\n b=%+v", a, b)
	}
}
