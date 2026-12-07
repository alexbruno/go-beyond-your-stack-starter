package domain

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeTempTaxonomy(t *testing.T, data string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "skills.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadTaxonomyValid(t *testing.T) {
	path := writeTempTaxonomy(t, `[
		{"id": 1, "name": "SQL", "parent_id": null},
		{"id": 2, "name": "PostgreSQL", "parent_id": 1}
	]`)
	tax, err := LoadTaxonomy(path)
	if err != nil {
		t.Fatalf("LoadTaxonomy: %v", err)
	}
	skills := tax.Skills()
	if len(skills) != 2 {
		t.Fatalf("expected 2 skills, got %d", len(skills))
	}
	if got := tax.SkillByID(2); got == nil || got.Name != "PostgreSQL" {
		t.Fatalf("SkillByID(2) = %v", got)
	}
	if got, ok := tax.Depth(2); !ok || got != 1 {
		t.Fatalf("Depth(2) = %d, %v", got, ok)
	}
	if got, ok := tax.Depth(1); !ok || got != 0 {
		t.Fatalf("Depth(1) = %d, %v", got, ok)
	}
	got, ok := tax.Path(2)
	if !ok || !reflect.DeepEqual(got, []string{"SQL", "PostgreSQL"}) {
		t.Fatalf("Path(2) = %v, %v", got, ok)
	}
}

func TestLoadTaxonomyRejectsEmpty(t *testing.T) {
	path := writeTempTaxonomy(t, `[]`)
	if _, err := LoadTaxonomy(path); err == nil {
		t.Fatal("expected error for empty taxonomy")
	}
}

func TestLoadTaxonomyRejectsDuplicateIDs(t *testing.T) {
	path := writeTempTaxonomy(t, `[
		{"id": 1, "name": "A", "parent_id": null},
		{"id": 1, "name": "B", "parent_id": null}
	]`)
	if _, err := LoadTaxonomy(path); err == nil {
		t.Fatal("expected error for duplicate ids")
	}
}

func TestLoadTaxonomyRejectsUnknownParent(t *testing.T) {
	path := writeTempTaxonomy(t, `[
		{"id": 1, "name": "A", "parent_id": 99}
	]`)
	if _, err := LoadTaxonomy(path); err == nil {
		t.Fatal("expected error for unknown parent")
	}
}

func TestLoadTaxonomyRejectsCycle(t *testing.T) {
	path := writeTempTaxonomy(t, `[
		{"id": 1, "name": "A", "parent_id": 2},
		{"id": 2, "name": "B", "parent_id": 1}
	]`)
	if _, err := LoadTaxonomy(path); err == nil {
		t.Fatal("expected error for cycle")
	}
}

func TestTaxonomySortedByName(t *testing.T) {
	path := writeTempTaxonomy(t, `[
		{"id": 2, "name": "Banana", "parent_id": null},
		{"id": 1, "name": "apple", "parent_id": null}
	]`)
	tax, err := LoadTaxonomy(path)
	if err != nil {
		t.Fatal(err)
	}
	skills := tax.Skills()
	if skills[0].Name != "apple" || skills[1].Name != "Banana" {
		t.Fatalf("expected case-insensitive name order, got %v", skills)
	}
}

func TestTaxonomyPathRoot(t *testing.T) {
	path := writeTempTaxonomy(t, `[
		{"id": 1, "name": "SQL", "parent_id": null}
	]`)
	tax, _ := LoadTaxonomy(path)
	got, ok := tax.Path(1)
	if !ok || !reflect.DeepEqual(got, []string{"SQL"}) {
		t.Fatalf("Path(1) = %v, %v", got, ok)
	}
	got, ok = tax.Path(999)
	if ok {
		t.Fatalf("expected not ok for unknown id, got %v", got)
	}
}
