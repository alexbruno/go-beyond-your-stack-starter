package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

func emptyProfile() domain.Profile {
	return domain.Profile{
		Skills:       []domain.ProfileSkill{},
		Goal:         nil,
		Progress:     map[int]domain.StepProgress{},
		GapOverrides: domain.GapOverrides{Added: []int{}, Removed: []int{}},
	}
}

func TestFileStoreMissingFileReturnsEmpty(t *testing.T) {
	dir := t.TempDir()
	fs := NewFileStore(filepath.Join(dir, "state.json"))
	p, err := fs.Load()
	if err != nil {
		t.Fatalf("Load missing file: %v", err)
	}
	if !reflect.DeepEqual(p, emptyProfile()) {
		t.Fatalf("expected empty profile, got %+v", p)
	}
}

func TestFileStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	fs := NewFileStore(path)

	p := domain.Profile{
		Skills:       []domain.ProfileSkill{{SkillID: 7, Level: domain.Beginner, Years: 2, Note: "daily"}},
		Goal:         &domain.Goal{Type: domain.RoleType, Description: "Go backend", TargetSkills: []int{52}},
		Progress:     map[int]domain.StepProgress{33: {Completed: true, Note: "finished"}},
		GapOverrides: domain.GapOverrides{Added: []int{13}, Removed: []int{}},
	}
	if err := fs.Save(p); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := fs.Load()
	if err != nil {
		t.Fatalf("Load after save: %v", err)
	}
	if !reflect.DeepEqual(got, p) {
		t.Fatalf("round trip mismatch:\n got=%+v\nwant=%+v", got, p)
	}

	// File mode must be 0600.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected file mode 0600, got %o", info.Mode().Perm())
	}
}

func TestFileStoreCorruptFileErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("{not valid json"), 0600); err != nil {
		t.Fatal(err)
	}
	fs := NewFileStore(path)
	if _, err := fs.Load(); err == nil {
		t.Fatal("expected error for corrupt file")
	}
}

func TestFileStoreV1MigrationLoadsEmptyProgress(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	// Legacy v1 state: version 1, no progress field.
	if err := os.WriteFile(path, []byte(`{"version":1,"profile":{"skills":[],"goal":null,"gapOverrides":{"added":[],"removed":[]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	fs := NewFileStore(path)
	got, err := fs.Load()
	if err != nil {
		t.Fatalf("Load v1: %v", err)
	}
	if got.Progress == nil || len(got.Progress) != 0 {
		t.Fatalf("expected empty progress after v1 migration, got %v", got.Progress)
	}
	// The next save must write version 2.
	if err := fs.Save(got); err != nil {
		t.Fatalf("Save after v1 load: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("saved state not json: %v", err)
	}
	if got, want := saved["version"], 2.; got != want {
		t.Fatalf("expected saved version 2, got %v", got)
	}
	profile, _ := saved["profile"].(map[string]any)
	if _, ok := profile["progress"]; !ok {
		t.Fatalf("expected saved profile to include progress, got %s", data)
	}
}

func TestFileStoreV2RoundTripNormalizesNullProgress(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	// v2 with null progress should normalize to {}.
	if err := os.WriteFile(path, []byte(`{"version":2,"profile":{"skills":[],"goal":null,"gapOverrides":{"added":[],"removed":[]},"progress":null}}`), 0600); err != nil {
		t.Fatal(err)
	}
	fs := NewFileStore(path)
	got, err := fs.Load()
	if err != nil {
		t.Fatalf("Load v2: %v", err)
	}
	if got.Progress == nil || len(got.Progress) != 0 {
		t.Fatalf("expected null progress normalized to {}, got %v", got.Progress)
	}
}

func TestFileStoreUnknownVersionErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte(`{"version":3,"profile":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	fs := NewFileStore(path)
	if _, err := fs.Load(); err == nil {
		t.Fatal("expected error for unknown version")
	}
}

func TestFileStoreNoTempLeftovers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	fs := NewFileStore(path)
	if err := fs.Save(emptyProfile()); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("expected only state.json, got %v", entries)
	}
}
