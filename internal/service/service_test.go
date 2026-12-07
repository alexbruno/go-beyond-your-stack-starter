package service

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
	"github.com/alexbruno/go-beyond-your-stack-starter/internal/storage"
)

func mustTax(t *testing.T) *domain.Taxonomy {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "skills.json")
	data := `[
		{"id": 7, "name": "JavaScript", "parent_id": null},
		{"id": 33, "name": "Node.js", "parent_id": 7},
		{"id": 113, "name": "Next.js", "parent_id": 33},
		{"id": 52, "name": "Golang", "parent_id": null},
		{"id": 13, "name": "Docker", "parent_id": null}
	]`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	tax, err := domain.LoadTaxonomy(path)
	if err != nil {
		t.Fatal(err)
	}
	return tax
}

func TestServiceDeepCopyRead(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Beginner, Years: 1}}, nil); err != nil {
		t.Fatal(err)
	}
	p, err := svc.Profile()
	if err != nil {
		t.Fatal(err)
	}
	p.Skills[0].SkillID = 999 // mutate the copy
	got, _ := svc.Profile()
	if len(got.Skills) != 1 || got.Skills[0].SkillID != 7 {
		t.Fatal("Profile() returned aliased slice")
	}
}

func TestServiceSaveProfilePersistsAndClearsRemoval(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// Set a goal first (overrides require a goal).
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	// Set overrides with a removal.
	if _, err := svc.SetOverrides(nil, []int{113}); err != nil {
		t.Fatal(err)
	}
	gv, _ := svc.Gap()
	if len(gv.Removed) != 1 || gv.Removed[0].ID != 113 {
		t.Fatalf("expected removed [113], got %+v", gv.Removed)
	}

	// Now set 113 as a goal target -> removal cleared.
	_, err = svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "Go backend", TargetSkills: []int{113}})
	if err != nil {
		t.Fatal(err)
	}
	gv, _ = svc.Gap()
	if len(gv.Removed) != 0 {
		t.Fatalf("expected removal cleared, got %+v", gv.Removed)
	}
	found := false
	for _, s := range gv.Automatic {
		if s.ID == 113 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected 113 in automatic, got %+v", gv.Automatic)
	}
}

func TestServicePersistenceAcrossInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	fs := storage.NewFileStore(path)
	tax := mustTax(t)
	svc, err := NewService(fs, tax)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SaveProfile([]domain.ProfileSkill{{SkillID: 7, Level: domain.Beginner, Years: 1}},
		&domain.Goal{Type: domain.RoleType, Description: "Go backend", TargetSkills: []int{52}})
	if err != nil {
		t.Fatal(err)
	}

	// New service backed by the same file should see the same profile.
	svc2, err := NewService(fs, tax)
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc2.Profile()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Skills) != 1 || p.Skills[0].SkillID != 7 {
		t.Fatalf("expected persisted skill, got %+v", p.Skills)
	}
	if p.Goal == nil || p.Goal.Type != domain.RoleType {
		t.Fatalf("expected persisted goal, got %+v", p.Goal)
	}
}

func TestServiceSetOverridesGoalRequired(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SetOverrides([]int{13}, nil)
	if err == nil {
		t.Fatal("expected goal_required error")
	}
}

func TestServiceGapView(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	gv, err := svc.Gap()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids(gv.Automatic), []int{7, 33, 113}) {
		t.Fatalf("automatic = %v", ids(gv.Automatic))
	}
	if len(gv.Effective) != 3 {
		t.Fatalf("effective = %v", ids(gv.Effective))
	}
}

func TestServiceGapEmptyWithoutGoal(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// Set a goal with an override.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetOverrides([]int{13}, nil); err != nil {
		t.Fatal(err)
	}
	gv, _ := svc.Gap()
	if len(gv.Effective) == 0 {
		t.Fatal("expected non-empty effective with goal")
	}

	// Clear the goal.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{}, nil); err != nil {
		t.Fatal(err)
	}
	gv, _ = svc.Gap()
	if len(gv.Automatic) != 0 {
		t.Fatalf("expected empty automatic without goal, got %v", ids(gv.Automatic))
	}
	if len(gv.Effective) != 0 {
		t.Fatalf("expected empty effective without goal, got %v", ids(gv.Effective))
	}
	// added/removed are still echoed.
	if len(gv.Added) != 1 || gv.Added[0].ID != 13 {
		t.Fatalf("expected added echoed [13], got %v", ids(gv.Added))
	}
}

func ids(skills []domain.Skill) []int {
	out := make([]int, 0, len(skills))
	for _, s := range skills {
		out = append(out, s.ID)
	}
	return out
}

func TestServiceTrimBeforeStorage(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	_, err = svc.SaveProfile([]domain.ProfileSkill{{
		SkillID: 7,
		Level:   domain.Beginner,
		Years:   1,
		Note:    "  hello  ",
	}},
		&domain.Goal{Type: domain.RoleType, Description: "  Go backend  ", TargetSkills: []int{52}})
	if err != nil {
		t.Fatal(err)
	}

	p, err := svc.Profile()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Skills) != 1 || p.Skills[0].Note != "hello" {
		t.Fatalf("expected trimmed note 'hello', got %q", p.Skills[0].Note)
	}
	if p.Goal == nil || p.Goal.Description != "Go backend" {
		t.Fatalf("expected trimmed description 'Go backend', got %q", p.Goal.Description)
	}
}

func TestServiceSaveProfileFiltersAddedOwned(t *testing.T) {
	store := &FakeStore{}
	tax := mustTax(t)
	svc, err := NewService(store, tax)
	if err != nil {
		t.Fatal(err)
	}

	// Add Docker (13) to gap overrides first (requires a goal).
	if _, err := svc.SaveProfile([]domain.ProfileSkill{},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetOverrides([]int{13}, nil); err != nil {
		t.Fatal(err)
	}
	gv, _ := svc.Gap()
	if len(gv.Added) != 1 || gv.Added[0].ID != 13 {
		t.Fatalf("expected added [13], got %v", ids(gv.Added))
	}

	// Now save a profile that owns Docker (13) -> added must be filtered out.
	if _, err := svc.SaveProfile([]domain.ProfileSkill{{SkillID: 13, Level: domain.Beginner, Years: 1}},
		&domain.Goal{Type: domain.RoleType, Description: "x", TargetSkills: []int{113}}); err != nil {
		t.Fatal(err)
	}
	gv, _ = svc.Gap()
	if len(gv.Added) != 0 {
		t.Fatalf("expected added to be empty (13 now owned), got %v", ids(gv.Added))
	}
}
