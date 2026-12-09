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

func skillIDs(skills []Skill) []int {
	out := make([]int, 0, len(skills))
	for _, s := range skills {
		out = append(out, s.ID)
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

func TestBuildPathBeginnerAncestorIsPending(t *testing.T) {
	tax := pathTax(t)
	// JavaScript(7) owned at Beginner -> partial, falls through to pending.
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{7: {SkillID: 7, Level: Beginner}}
	view := BuildPath(tax, []*Skill{tax.SkillByID(7), tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, map[int]StepProgress{})

	if len(view.Steps) != 3 {
		t.Fatalf("expected 3 steps, got %d: %v", len(view.Steps), stepIDs(view.Steps))
	}
	if got := stepIDs(view.Steps); !reflect.DeepEqual(got, []int{7, 33, 113}) {
		t.Fatalf("expected order [7 33 113], got %v", got)
	}
	// Step 7 (Beginner, root): no ancestors -> no prerequisites, build focus.
	seven := view.Steps[0]
	if len(seven.OwnedPrerequisites) != 0 || len(seven.PendingPrerequisites) != 0 {
		t.Fatalf("expected step 7 no prerequisites, got owned=%v pending=%v", seven.OwnedPrerequisites, seven.PendingPrerequisites)
	}
	if seven.StudyFocus != FocusBuild {
		t.Fatalf("expected build focus for step 7, got %s", seven.StudyFocus)
	}
	// Step 33: ancestor 7 is Beginner (not owned) -> pending (blocking), foundation focus.
	thirtyThree := view.Steps[1]
	if len(thirtyThree.OwnedPrerequisites) != 0 {
		t.Fatalf("expected empty owned prerequisites for 33, got %v", thirtyThree.OwnedPrerequisites)
	}
	if got := skillIDs(thirtyThree.PendingPrerequisites); !reflect.DeepEqual(got, []int{7}) {
		t.Fatalf("expected pending [7] for 33, got %v", got)
	}
	if thirtyThree.StudyFocus != FocusFoundation {
		t.Fatalf("expected foundation focus for 33, got %s", thirtyThree.StudyFocus)
	}
	// Next step is 7 (first incomplete step whose ancestors are all satisfied).
	if view.NextStepID == nil || *view.NextStepID != 7 {
		t.Fatalf("expected nextStepId 7, got %v", view.NextStepID)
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

func TestBuildPathManualAddOutOfPathAncestorsAreContext(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 52, "name": "Golang", "parent_id": null},
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	// Profile empty. Goal target Golang(52). Manual add Next.js(113).
	// Effective gap: Golang(52) and Next.js(113).
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{52}}
	profile := map[int]ProfileSkill{}
	overrides := GapOverrides{Added: []int{113}}
	view := BuildPath(tax, []*Skill{tax.SkillByID(52), tax.SkillByID(113)},
		goal, overrides, profile, map[int]StepProgress{})

	if len(view.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(view.Steps))
	}
	got := stepIDs(view.Steps)
	if !reflect.DeepEqual(got, []int{52, 113}) {
		t.Fatalf("expected order [52, 113], got %v", got)
	}
	// Golang first (depth 0).
	golang := view.Steps[0]
	nextjs := view.Steps[1]
	if golang.Skill.ID != 52 || golang.Role != RoleTarget {
		t.Fatalf("expected step 52 target, got %+v", golang)
	}
	if nextjs.Skill.ID != 113 || nextjs.Role != RoleManual {
		t.Fatalf("expected step 113 manual, got %+v", nextjs)
	}
	// Next.js ancestors JavaScript/Node.js are out-of-path context, not pending.
	if len(nextjs.PendingPrerequisites) != 0 {
		t.Fatalf("expected no pending prereqs, got %v", nextjs.PendingPrerequisites)
	}
	if got := skillIDs(nextjs.ContextPrerequisites); !reflect.DeepEqual(got, []int{7, 33}) {
		t.Fatalf("expected context [7, 33], got %v", got)
	}
	// Initially next step is Golang (52).
	if view.NextStepID == nil || *view.NextStepID != 52 {
		t.Fatalf("expected nextStepId 52, got %v", view.NextStepID)
	}
	if view.State != StateInProgress || view.Percent != 0 {
		t.Fatalf("expected in_progress 0%%, got %s %d%%", view.State, view.Percent)
	}

	// Complete Golang(52) -> Next.js(113) becomes the next step (context does
	// not block).
	progress := map[int]StepProgress{52: {Completed: true}}
	view2 := BuildPath(tax, []*Skill{tax.SkillByID(52), tax.SkillByID(113)},
		goal, overrides, profile, progress)
	if view2.NextStepID == nil || *view2.NextStepID != 113 {
		t.Fatalf("expected nextStepId 113 after completing Golang, got %v", view2.NextStepID)
	}
	if view2.State != StateInProgress || view2.Percent != 50 {
		t.Fatalf("expected in_progress 50%%, got %s %d%%", view2.State, view2.Percent)
	}
	nj := view2.Steps[1]
	if len(nj.PendingPrerequisites) != 0 {
		t.Fatalf("expected Next.js no pending, got %v", nj.PendingPrerequisites)
	}
	if got := skillIDs(nj.ContextPrerequisites); !reflect.DeepEqual(got, []int{7, 33}) {
		t.Fatalf("expected Next.js context [7, 33], got %v", got)
	}
	if nj.StudyFocus != FocusFoundation {
		t.Fatalf("expected foundation focus (context present), got %s", nj.StudyFocus)
	}
}

func TestBuildPathManualAddActiveAncestorStillBlocks(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	// Profile empty. Goal target Next.js(113). Manual add Node.js(33).
	// Effective gap: Node.js(33) and Next.js(113); JavaScript(7) is out of path.
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{}
	overrides := GapOverrides{Added: []int{33}}
	view := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, overrides, profile, map[int]StepProgress{})

	if len(view.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(view.Steps))
	}
	got := stepIDs(view.Steps)
	if !reflect.DeepEqual(got, []int{33, 113}) {
		t.Fatalf("expected order [33, 113], got %v", got)
	}
	nextjs := view.Steps[1]
	// Node.js(33) is an active incomplete ancestor -> pending (blocking).
	if len(nextjs.PendingPrerequisites) != 1 || nextjs.PendingPrerequisites[0].ID != 33 {
		t.Fatalf("expected pending [33], got %v", nextjs.PendingPrerequisites)
	}
	// JavaScript(7) is out-of-path context.
	if got := skillIDs(nextjs.ContextPrerequisites); !reflect.DeepEqual(got, []int{7}) {
		t.Fatalf("expected context [7], got %v", got)
	}
	// Next step is Node.js(33), not Next.js(113), because the active ancestor
	// is incomplete.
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

func TestBuildPathNotesNonNilAndLegacySynthesis(t *testing.T) {
	tax := pathTax(t)
	goal := &Goal{Type: RoleType, Description: "x", TargetSkills: []int{113}}
	profile := map[int]ProfileSkill{7: {SkillID: 7, Level: Advanced}}

	// Step 33 has legacy Note without Notes -> synthesized as 1 entry.
	// Step 113 has no progress -> non-nil empty []StepNote{}.
	progress := map[int]StepProgress{
		33: {Completed: false, Note: "legacy note"},
	}
	view := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, progress)

	if len(view.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(view.Steps))
	}
	if view.Steps[0].Notes == nil || len(view.Steps[0].Notes) != 1 ||
		view.Steps[0].Notes[0].Text != "legacy note" || view.Steps[0].Notes[0].CreatedAt != "" {
		t.Fatalf("expected synthesized legacy note for step 33, got %+v", view.Steps[0].Notes)
	}
	if view.Steps[1].Notes == nil || len(view.Steps[1].Notes) != 0 {
		t.Fatalf("expected non-nil empty notes for step 113, got %#v", view.Steps[1].Notes)
	}

	// Explicit Notes take precedence and are copied without aliasing.
	srcNotes := []StepNote{
		{Text: "newest", CreatedAt: "2026-12-08T10:00:00Z"},
		{Text: "older", CreatedAt: "2026-12-08T09:00:00Z"},
	}
	progress[33] = StepProgress{Completed: true, Note: "newest", Notes: srcNotes}
	view2 := BuildPath(tax, []*Skill{tax.SkillByID(33), tax.SkillByID(113)},
		goal, GapOverrides{}, profile, progress)

	if !reflect.DeepEqual(view2.Steps[0].Notes, srcNotes) {
		t.Fatalf("expected explicit notes %+v, got %+v", srcNotes, view2.Steps[0].Notes)
	}
	view2.Steps[0].Notes[0].Text = "mutated"
	if srcNotes[0].Text != "newest" {
		t.Fatal("BuildPath aliased StepProgress.Notes slice")
	}
}
