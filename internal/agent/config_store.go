package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

const (
	// configFileVersion is the on-disk schema version for data/agent.json.
	configFileVersion = 1
	// defaultDirPerm is the permission for the data directory.
	defaultDirPerm = 0o700
	// defaultFilePerm is the permission for the agent config file (0600).
	defaultFilePerm = 0o600
)

// configEnvelope is the on-disk JSON envelope for agent config.
type configEnvelope struct {
	Version int    `json:"version"`
	Config  Config `json:"config"`
}

// ConfigStore is the consumer-owned persistence seam for agent configuration.
type ConfigStore interface {
	// Load returns the persisted config and whether it is configured. A missing
	// file yields not-configured with no error. Corrupt/unknown-version files
	// yield not-configured with a safe log warning (contents never logged).
	Load() (Config, bool, error)
	// Save atomically replaces the config file (temp + fsync + rename, 0600).
	Save(cfg Config) error
	// Clear removes the config file.
	Clear() error
}

// FileConfigStore persists agent configuration to data/agent.json.
type FileConfigStore struct {
	path string
}

// NewFileConfigStore returns a FileConfigStore for the given config path.
func NewFileConfigStore(path string) *FileConfigStore {
	return &FileConfigStore{path: path}
}

// Load reads the agent config from disk.
func (fs *FileConfigStore) Load() (Config, bool, error) {
	data, err := os.ReadFile(fs.path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, false, nil
		}
		return Config{}, false, fmt.Errorf("read agent config %q: %w", fs.path, err)
	}

	var env configEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		log.Printf("agent: corrupt config %q; treating as not configured", fs.path)
		return Config{}, false, nil
	}

	if env.Version != configFileVersion {
		log.Printf("agent: unknown config version %d in %q; treating as not configured", env.Version, fs.path)
		return Config{}, false, nil
	}

	if !IsConfigured(env.Config) {
		log.Printf("agent: invalid config in %q; treating as not configured", fs.path)
		return Config{}, false, nil
	}

	return env.Config, true, nil
}

// Save atomically replaces the agent config file.
func (fs *FileConfigStore) Save(cfg Config) error {
	dir := filepath.Dir(fs.path)
	if err := os.MkdirAll(dir, defaultDirPerm); err != nil {
		return fmt.Errorf("create agent config dir %q: %w", dir, err)
	}

	env := configEnvelope{Version: configFileVersion, Config: cfg}
	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal agent config: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".agent-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp agent config file: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := func() {
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("write agent config temp file: %w", err)
	}
	if err := tmp.Chmod(defaultFilePerm); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("chmod agent config temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("sync agent config temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close agent config temp file: %w", err)
	}
	if err := os.Rename(tmpName, fs.path); err != nil {
		cleanup()
		return fmt.Errorf("rename agent config file to %q: %w", fs.path, err)
	}
	return nil
}

// Clear removes the agent config file. A missing file is not an error.
func (fs *FileConfigStore) Clear() error {
	if err := os.Remove(fs.path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove agent config %q: %w", fs.path, err)
	}
	return nil
}
