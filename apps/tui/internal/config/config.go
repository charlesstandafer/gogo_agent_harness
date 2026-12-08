// Package config manages persistent Gogo TUI configuration under ~/.gogo/config.json,
// tracking installed ACP agent paths and the default ACP and model used to execute
// work through the noharness bridge.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DirName is the default directory name created under the user's home directory.
	DirName = ".gogo"
	// FileName is the JSON configuration file stored inside DirName.
	FileName = "config.json"
	// EnvHome overrides the default ~/.gogo directory when set.
	EnvHome = "GOGO_HOME"
)

// ACPInstall records a locally installed ACP agent binary and its machine path.
type ACPInstall struct {
	Path        string   `json:"path"`
	Args        []string `json:"args,omitempty"`
	Version     string   `json:"version,omitempty"`
	Method      string   `json:"method,omitempty"`
	InstalledAt string   `json:"installed_at,omitempty"`
}

// Clone returns a deep copy of ACPInstall.
func (i ACPInstall) Clone() ACPInstall {
	cp := i
	if i.Args != nil {
		cp.Args = make([]string, len(i.Args))
		copy(cp.Args, i.Args)
	}
	return cp
}

// Config holds the Gogo TUI configuration loaded on launch from ~/.gogo/config.json.
type Config struct {
	DefaultACP    string                `json:"default_acp"`
	DefaultModel  string                `json:"default_model"`
	DefaultEffort string                `json:"default_effort,omitempty"`
	ACPInstalls   map[string]ACPInstall `json:"acp_installs"`
}

// DefaultConfig returns an empty initialized Config with sensible defaults.
func DefaultConfig() Config {
	return Config{
		ACPInstalls: make(map[string]ACPInstall),
	}
}

// Clone returns a deep copy of Config so callers cannot mutate shared state.
func (c Config) Clone() Config {
	cp := c
	cp.ACPInstalls = make(map[string]ACPInstall, len(c.ACPInstalls))
	for k, v := range c.ACPInstalls {
		cp.ACPInstalls[k] = v.Clone()
	}
	return cp
}

// DefaultDir returns the Gogo configuration directory ($GOGO_HOME or ~/.gogo).
func DefaultDir() (string, error) {
	if env := strings.TrimSpace(os.Getenv(EnvHome)); env != "" {
		return filepath.Abs(env)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(home, DirName), nil
}

// Store reads and atomically writes Config inside a Gogo directory (default ~/.gogo).
type Store struct {
	dir  string
	path string
	now  func() time.Time
}

// StoreOption configures a Store.
type StoreOption func(*Store)

// WithClock overrides the clock used for InstalledAt timestamps.
func WithClock(now func() time.Time) StoreOption {
	return func(s *Store) {
		if now != nil {
			s.now = now
		}
	}
}

// NewStore creates a Store rooted at dir, creating dir if it does not exist.
func NewStore(dir string, opts ...StoreOption) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("gogo config dir must not be empty")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve gogo config dir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o700); err != nil {
		return nil, fmt.Errorf("create gogo config dir %s: %w", absDir, err)
	}
	s := &Store{
		dir:  absDir,
		path: filepath.Join(absDir, FileName),
		now:  time.Now,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// DefaultStore creates a Store in the user's ~/.gogo directory (or $GOGO_HOME).
func DefaultStore(opts ...StoreOption) (*Store, error) {
	dir, err := DefaultDir()
	if err != nil {
		return nil, err
	}
	return NewStore(dir, opts...)
}

// Dir returns the Gogo directory path (e.g. C:\Users\kelso\.gogo).
func (s *Store) Dir() string { return s.dir }

// Path returns the full config.json file path.
func (s *Store) Path() string { return s.path }

// Load reads config.json from disk. If the file does not exist yet, it returns
// DefaultConfig() with a nil error.
func (s *Store) Load() (Config, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultConfig(), nil
		}
		return Config{}, fmt.Errorf("read gogo config %s: %w", s.path, err)
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse gogo config %s: %w", s.path, err)
	}
	if cfg.ACPInstalls == nil {
		cfg.ACPInstalls = make(map[string]ACPInstall)
	}
	return cfg, nil
}

// LoadOrInit reads config.json if it exists, or creates a default config.json
// on disk on first launch so the file is immediately available to inspect or edit.
func (s *Store) LoadOrInit() (Config, error) {
	if _, err := os.Stat(s.path); errors.Is(err, os.ErrNotExist) {
		cfg := DefaultConfig()
		if saveErr := s.Save(cfg); saveErr != nil {
			return Config{}, saveErr
		}
		return cfg, nil
	}
	return s.Load()
}

// Save atomically persists cfg to config.json.
func (s *Store) Save(cfg Config) error {
	cp := cfg.Clone()
	raw, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal gogo config: %w", err)
	}
	raw = append(raw, '\n')
	return writeFileAtomic(s.path, raw, 0o600)
}

// RecordInstall records or updates an ACP agent's installed machine path in
// config.json. If DefaultACP is unset, agentID becomes the default ACP.
func (s *Store) RecordInstall(agentID string, inst ACPInstall) (Config, error) {
	if strings.TrimSpace(agentID) == "" {
		return Config{}, errors.New("agent id must not be empty")
	}
	if strings.TrimSpace(inst.Path) == "" {
		return Config{}, errors.New("install path must not be empty")
	}

	cfg, err := s.Load()
	if err != nil {
		return Config{}, err
	}
	entry := inst.Clone()
	if entry.InstalledAt == "" {
		entry.InstalledAt = s.now().UTC().Format(time.RFC3339)
	}
	cfg.ACPInstalls[agentID] = entry
	if cfg.DefaultACP == "" {
		cfg.DefaultACP = agentID
	}
	if err := s.Save(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SetDefaultACP sets the default ACP agent ID and persists config.json.
func (s *Store) SetDefaultACP(agentID string) (Config, error) {
	cfg, err := s.Load()
	if err != nil {
		return Config{}, err
	}
	cfg.DefaultACP = strings.TrimSpace(agentID)
	if err := s.Save(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SetDefaultModel sets the default model ID (and optional reasoning effort when
// non-empty) and persists config.json.
func (s *Store) SetDefaultModel(model, effort string) (Config, error) {
	cfg, err := s.Load()
	if err != nil {
		return Config{}, err
	}
	cfg.DefaultModel = strings.TrimSpace(model)
	if effort != "" {
		cfg.DefaultEffort = strings.TrimSpace(effort)
	}
	if err := s.Save(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create parent dir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config file %s: %w", path, err)
	}
	cleanup = false
	return nil
}
