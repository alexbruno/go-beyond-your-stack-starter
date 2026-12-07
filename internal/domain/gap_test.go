package domain

import (
	"reflect"
	"testing"
)

func skillPtr(tax *Taxonomy, id int) *Skill {
	return tax.SkillByID(id)
}

func ids(skills []*Skill) []int {
	out := make([]int, 0, len(skills))
	for _, s := range skills {
		out = append(out, s.ID)
	}
	return out
}

func TestAutomaticGapTargetsPlusAncestors(t *testing.T) {
	tax, err := LoadTaxonomyFromJSON(`[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	if err != nil {
		t.Fatal(err)
	}
	got := AutomaticGap(tax, []int{113}, map[int]struct{}{})
	if !reflect.DeepEqual(ids(got), []int{7, 33, 113}) {
		t.Fatalf("automatic = %v", ids(got))
	}
}

func TestAutomaticGapSubtractsOwned(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	got := AutomaticGap(tax, []int{113}, map[int]struct{}{7: {}})
	if !reflect.DeepEqual(ids(got), []int{33, 113}) {
		t.Fatalf("automatic = %v", ids(got))
	}
}

func TestAutomaticGapAncestorOwnedTargetMissing(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 92, "name": "SQL", "parent_id": null},
		{"id": 14, "name": "PostgreSQL", "parent_id": 92}
	]`)
	got := AutomaticGap(tax, []int{14}, map[int]struct{}{92: {}})
	if !reflect.DeepEqual(ids(got), []int{14}) {
		t.Fatalf("automatic = %v", ids(got))
	}
}

func TestAutomaticGapNoGoal(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 92, "name": "SQL", "parent_id": null}
	]`)
	got := AutomaticGap(tax, nil, map[int]struct{}{92: {}})
	if len(got) != 0 {
		t.Fatalf("expected empty, got %v", ids(got))
	}
}

func TestAutomaticGapDedupeParentAndChildTargets(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	got := AutomaticGap(tax, []int{33, 113}, map[int]struct{}{})
	if !reflect.DeepEqual(ids(got), []int{7, 33, 113}) {
		t.Fatalf("automatic = %v", ids(got))
	}
}

func TestOrderingDepthAscNameAsc(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 13, "name": "Docker", "parent_id": null},
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	got := AutomaticGap(tax, []int{13, 113}, map[int]struct{}{})
	if !reflect.DeepEqual(ids(got), []int{13, 7, 33, 113}) {
		t.Fatalf("automatic = %v", ids(got))
	}
}

func TestEffectiveGapFormula(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 13, "name": "Docker", "parent_id": null},
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	automatic := AutomaticGap(tax, []int{113}, map[int]struct{}{})
	effective := EffectiveGap(tax, automatic, []int{13}, []int{113}, map[int]struct{}{})
	if !reflect.DeepEqual(ids(effective), []int{13, 7, 33}) {
		t.Fatalf("effective = %v", ids(effective))
	}
}

func TestEffectiveGapRemovalWinsOverlap(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 13, "name": "Docker", "parent_id": null},
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	automatic := AutomaticGap(tax, []int{113}, map[int]struct{}{})
	effective := EffectiveGap(tax, automatic, []int{113}, []int{113}, map[int]struct{}{})
	if !reflect.DeepEqual(ids(effective), []int{7, 33}) {
		t.Fatalf("effective = %v", ids(effective))
	}
}

func TestGapResolvesAddedAndRemoved(t *testing.T) {
	tax, _ := LoadTaxonomyFromJSON(`[
		{"id": 13, "name": "Docker", "parent_id": null},
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33}
	]`)
	auto, added, removed, effective := Gap(tax, []int{113}, []int{13}, []int{113}, map[int]struct{}{})
	if !reflect.DeepEqual(ids(auto), []int{7, 33, 113}) {
		t.Fatalf("auto = %v", ids(auto))
	}
	if !reflect.DeepEqual(ids(added), []int{13}) {
		t.Fatalf("added = %v", ids(added))
	}
	if !reflect.DeepEqual(ids(removed), []int{113}) {
		t.Fatalf("removed = %v", ids(removed))
	}
	if !reflect.DeepEqual(ids(effective), []int{13, 7, 33}) {
		t.Fatalf("effective = %v", ids(effective))
	}
}
