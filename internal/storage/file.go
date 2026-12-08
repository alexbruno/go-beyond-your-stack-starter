package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

const (
	stateFileVersion = 2
	defaultDirPerm   = 0o700
	defaultFilePerm  = 0o600
)

// normalizeProgress ensures the progress map is non-nil (serialized as {}).
func normalizeProgress(p *domain.Profile) {
	if p.Progress == nil {
		p.Progress = map[int]domain.StepProgress{}
	}
}

// stateEnvelope is the on-disk JSON envelope (schema-versioned for future migrations).
type stateEnvelope struct {
	Version int            `json:"version"`
	Profile domain.Profile `json:"profile"`
}

// FileStore persists a profile as an atomic, schema-versioned JSON file under data/.
type FileStore struct {
	path string
}

// NewFileStore returns a FileStore for the given state file path.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Load reads the profile from disk. A missing file yields an empty profile
// with no error; a corrupt, unreadable or unknown-version file is an error.
func (fs *FileStore) Load() (domain.Profile, error) {
	data, err := os.ReadFile(fs.path)
	if err != nil {
		if os.IsNotExist(err) {
			return domain.Profile{
				Skills:       []domain.ProfileSkill{},
				Progress:     map[int]domain.StepProgress{},
				GapOverrides: domain.GapOverrides{Added: []int{}, Removed: []int{}},
			}, nil
		}
		return domain.Profile{}, fmt.Errorf("read state %q: %w", fs.path, err)
	}

	var env stateEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return domain.Profile{}, fmt.Errorf("parse state %q: %w", fs.path, err)
	}

	switch env.Version {
	case 1:
		// Legacy v1 compatibility: migrate v1 (no progress) with empty progress.
		env.Profile.Progress = map[int]domain.StepProgress{}
	case 2:
		// Normalize progress to {} when null.
		normalizeProgress(&env.Profile)
	default:
		return domain.Profile{}, fmt.Errorf("unsupported state version %d in %q (expected %d)", env.Version, fs.path, stateFileVersion)
	}

	// Materialize empty slices so JSON never serializes null.
	if env.Profile.Skills == nil {
		env.Profile.Skills = []domain.ProfileSkill{}
	}
	if env.Profile.GapOverrides.Added == nil {
		env.Profile.GapOverrides.Added = []int{}
	}
	if env.Profile.GapOverrides.Removed == nil {
		env.Profile.GapOverrides.Removed = []int{}
	}
	return env.Profile, nil
}

// Save atomically replaces the state file: temp file in the same directory,
// fsync, chmod 0600, then os.Rename over the target.
func (fs *FileStore) Save(profile domain.Profile) error {
	dir := filepath.Dir(fs.path)
	if err := os.MkdirAll(dir, defaultDirPerm); err != nil {
		return fmt.Errorf("create state dir %q: %w", dir, err)
	}

	normalizeProgress(&profile)
	env := stateEnvelope{Version: stateFileVersion, Profile: profile}
	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state file: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := func() {
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("write state temp file: %w", err)
	}
	if err := tmp.Chmod(defaultFilePerm); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("chmod state temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("sync state temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close state temp file: %w", err)
	}
	if err := os.Rename(tmpName, fs.path); err != nil {
		cleanup()
		return fmt.Errorf("rename state file to %q: %w", fs.path, err)
	}
	return nil
}
