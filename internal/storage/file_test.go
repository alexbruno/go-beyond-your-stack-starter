package storage

import (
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

func TestFileStoreUnknownVersionErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte(`{"version":2,"profile":{}}`), 0600); err != nil {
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
