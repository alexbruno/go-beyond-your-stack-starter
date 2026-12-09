package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

func TestFileStoreLoadNullSlices(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	// v2 state with null slices should materialize to non-nil empty slices.
	if err := os.WriteFile(path, []byte(`{"version":2,"profile":{"skills":null,"goal":null,"gapOverrides":{"added":null,"removed":null},"progress":null}}`), 0600); err != nil {
		t.Fatal(err)
	}
	fs := NewFileStore(path)
	got, err := fs.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Skills == nil {
		t.Fatal("expected Skills to be non-nil empty slice")
	}
	if got.GapOverrides.Added == nil {
		t.Fatal("expected GapOverrides.Added to be non-nil empty slice")
	}
	if got.GapOverrides.Removed == nil {
		t.Fatal("expected GapOverrides.Removed to be non-nil empty slice")
	}
}

// TestFileStoreLoadReadError covers SPEC §4.1 R5 / AC-5: Load must return a
// wrapped error when the state file exists but cannot be read (e.g. no read
// permission), rather than returning an empty profile.
func TestFileStoreLoadReadError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(path, 0o600)

	fs := NewFileStore(path)
	if _, err := fs.Load(); err == nil {
		t.Fatal("expected Load to error on unreadable file")
	}
}

// TestFileStoreSaveDirNotCreatable covers SPEC §4.1 R5 / AC-5: Save must
// return a wrapped error when the state file's parent cannot be created as a
// directory, leave the destination untouched, and leave no .tmp file behind.
func TestFileStoreSaveDirNotCreatable(t *testing.T) {
	dir := t.TempDir()
	// Make the would-be parent path a regular file so MkdirAll cannot create it.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocker, "state.json")
	fs := NewFileStore(path)

	// Destination does not exist yet.
	if _, err := os.Stat(path); err == nil {
		t.Fatal("destination should not exist yet")
	}

	err := fs.Save(emptyProfile())
	if err == nil {
		t.Fatal("expected Save to error when dir cannot be created")
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("expected wrapped error, got %v", err)
	}

	// Destination untouched.
	if _, err := os.Stat(path); err == nil {
		t.Fatal("destination should still not exist after failed Save")
	}

	// No .tmp file remains in the parent dir (blocker is a file, not a dir).
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" || strings.HasPrefix(e.Name(), ".state-") {
			t.Fatalf("unexpected temp file leftover: %s", e.Name())
		}
	}
}

// TestFileStoreSaveReadOnlyDir covers SPEC §4.1 R5 / AC-5: Save must return a
// wrapped error when the target directory is not writable, leave the
// destination untouched, and leave no .tmp file behind.
func TestFileStoreSaveReadOnlyDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	fs := NewFileStore(path)

	// First a successful save to create the directory.
	if err := fs.Save(emptyProfile()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)

	// Overwrite should fail because the directory is not writable.
	orig, _ := os.ReadFile(path)
	err := fs.Save(emptyProfile())
	if err == nil {
		t.Fatal("expected Save to error on read-only dir")
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("expected wrapped error, got %v", err)
	}

	// Destination untouched.
	got, _ := os.ReadFile(path)
	if string(got) != string(orig) {
		t.Fatal("destination was modified by failed Save")
	}

	// No .tmp file remains.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".state-") {
			t.Fatalf("unexpected temp file leftover: %s", e.Name())
		}
	}
}

// TestFileStoreSaveRenameFailure covers SPEC §4.1 R5 / AC-5: Save must return
// a wrapped error when os.Rename cannot replace the destination (e.g. the
// destination path is an existing directory), leave the destination untouched,
// and leave no .tmp file behind.
func TestFileStoreSaveRenameFailure(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "dest")
	if err := os.Mkdir(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	fs := NewFileStore(dest)

	err := fs.Save(emptyProfile())
	if err == nil {
		t.Fatal("expected Save to error when destination is a directory")
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("expected wrapped error, got %v", err)
	}

	// Destination untouched (still a directory).
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatal("destination was replaced by failed Save")
	}

	// No .tmp file remains.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".state-") {
			t.Fatalf("unexpected temp file leftover: %s", e.Name())
		}
	}
}
