package session

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrSessionNotFound is returned when a requested session ID does not exist.
var ErrSessionNotFound = errors.New("session not found")

// ErrInvalidSessionID is returned when a session ID contains unsafe path characters.
var ErrInvalidSessionID = errors.New("invalid session id")

// Store manages a root directory containing per-session directories.
type Store struct {
	root string
}

// NewStore creates a Store rooted at dir, creating the root directory if needed.
func NewStore(root string) (*Store, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("session store root must not be empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve store root: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("create store root: %w", err)
	}
	return &Store{root: abs}, nil
}

// Root returns the absolute path of the store root directory.
func (s *Store) Root() string {
	return s.root
}

// Session represents one persistent session directory on disk.
type Session struct {
	ID         string
	Dir        string
	Config     Config
	Meta       Meta
	Transcript *Transcript

	mu sync.Mutex
}

// Create initializes a new session directory with config.json, .state/meta.json,
// log/outputs/, and an empty transcript.json.
func (s *Store) Create(cfg Config) (*Session, error) {
	id, err := newSessionID()
	if err != nil {
		return nil, err
	}
	return s.CreateWithID(id, cfg)
}

// CreateWithID initializes a new session directory with an explicit ID.
func (s *Store) CreateWithID(id string, cfg Config) (*Session, error) {
	if err := validateSessionID(id); err != nil {
		return nil, err
	}
	dir := filepath.Join(s.root, id)
	for _, sub := range []string{
		dir,
		filepath.Join(dir, ".state"),
		filepath.Join(dir, "log"),
		filepath.Join(dir, "log", "outputs"),
	} {
		if err := os.MkdirAll(sub, 0o700); err != nil {
			return nil, fmt.Errorf("create session subdir %s: %w", sub, err)
		}
	}

	now := time.Now().Unix()
	sess := &Session{
		ID:     id,
		Dir:    dir,
		Config: cfg.Clone(),
		Meta: Meta{
			SessionID:     id,
			CreatedAtUnix: now,
			UpdatedAtUnix: now,
		},
		Transcript: NewTranscript(dir),
	}

	if err := sess.SaveConfig(); err != nil {
		return nil, err
	}
	if err := sess.SaveMeta(); err != nil {
		return nil, err
	}
	if err := sess.Transcript.Save(true); err != nil {
		return nil, err
	}
	return sess, nil
}

// Open loads an existing session from disk by ID.
func (s *Store) Open(id string) (*Session, error) {
	if err := validateSessionID(id); err != nil {
		return nil, err
	}
	dir := filepath.Join(s.root, id)
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrSessionNotFound, id)
		}
		return nil, fmt.Errorf("stat session %s: %w", id, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: %s", ErrSessionNotFound, id)
	}

	cfgBytes, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		return nil, fmt.Errorf("read session config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		return nil, fmt.Errorf("parse session config: %w", err)
	}

	meta := Meta{SessionID: id}
	if metaBytes, err := os.ReadFile(filepath.Join(dir, ".state", "meta.json")); err == nil {
		if err := json.Unmarshal(metaBytes, &meta); err != nil {
			return nil, fmt.Errorf("parse session meta: %w", err)
		}
	}

	tr := NewTranscript(dir)
	if err := tr.Load(); err != nil {
		return nil, err
	}

	return &Session{
		ID:         id,
		Dir:        dir,
		Config:     cfg,
		Meta:       meta,
		Transcript: tr,
	}, nil
}

// List returns metadata for all valid sessions in the store, sorted newest first.
func (s *Store) List() ([]Meta, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, fmt.Errorf("read store dir: %w", err)
	}
	out := make([]Meta, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sess, err := s.Open(entry.Name())
		if err != nil {
			continue
		}
		out = append(out, sess.Meta)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAtUnix != out[j].UpdatedAtUnix {
			return out[i].UpdatedAtUnix > out[j].UpdatedAtUnix
		}
		return out[i].SessionID < out[j].SessionID
	})
	return out, nil
}

// Fork clones an existing session directory into a brand-new session ID.
func (s *Store) Fork(sourceID string) (*Session, error) {
	src, err := s.Open(sourceID)
	if err != nil {
		return nil, err
	}
	newID, err := newSessionID()
	if err != nil {
		return nil, err
	}
	dstDir := filepath.Join(s.root, newID)
	if err := copyDir(src.Dir, dstDir); err != nil {
		_ = os.RemoveAll(dstDir)
		return nil, fmt.Errorf("fork session %s: %w", sourceID, err)
	}

	forked, err := s.Open(newID)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	forked.Meta.SessionID = newID
	forked.Meta.CreatedAtUnix = now
	forked.Meta.UpdatedAtUnix = now
	if err := forked.SaveMeta(); err != nil {
		return nil, err
	}
	return forked, nil
}

// Delete removes a session directory from disk.
func (s *Store) Delete(id string) error {
	if err := validateSessionID(id); err != nil {
		return err
	}
	dir := filepath.Join(s.root, id)
	if _, err := os.Stat(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrSessionNotFound, id)
		}
		return fmt.Errorf("stat session %s: %w", id, err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("delete session %s: %w", id, err)
	}
	return nil
}

// SaveConfig atomically persists config.json.
func (s *Session) SaveConfig() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.MarshalIndent(s.Config, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	raw = append(raw, '\n')
	return writeFileAtomic(filepath.Join(s.Dir, "config.json"), raw, 0o600)
}

// SaveMeta atomically persists .state/meta.json.
func (s *Session) SaveMeta() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Meta.UpdatedAtUnix = time.Now().Unix()
	raw, err := json.MarshalIndent(s.Meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal meta: %w", err)
	}
	raw = append(raw, '\n')
	return writeFileAtomic(filepath.Join(s.Dir, ".state", "meta.json"), raw, 0o600)
}

// WritePrompt persists the rendered system prompt to prompt.md.
func (s *Session) WritePrompt(content string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeFileAtomic(filepath.Join(s.Dir, "prompt.md"), []byte(content), 0o600)
}

// WriteEditorState persists lightweight editor sync metadata to .state/editor_state.json.
func (s *Session) WriteEditorState(state EditorState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal editor state: %w", err)
	}
	raw = append(raw, '\n')
	return writeFileAtomic(filepath.Join(s.Dir, ".state", "editor_state.json"), raw, 0o600)
}

// OutputPath returns the path for the k-th full tool output file.
func (s *Session) OutputPath(callSeq int) string {
	return filepath.Join(s.Dir, "log", "outputs", fmt.Sprintf("%04d.txt", callSeq))
}

// AppendJournal appends one immutable NDJSON line to log/journal.jsonl.
func (s *Session) AppendJournal(kind string, fields map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := JournalEntry{
		TimestampUnix: float64(time.Now().UnixNano()) / 1e9,
		Kind:          kind,
		Fields:        fields,
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal journal entry: %w", err)
	}
	line = append(line, '\n')

	f, err := os.OpenFile(filepath.Join(s.Dir, "log", "journal.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open journal: %w", err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(line); err != nil {
		return fmt.Errorf("write journal: %w", err)
	}
	return nil
}

// ReadJournal reads all immutable journal entries from log/journal.jsonl.
func (s *Session) ReadJournal() ([]JournalEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.Open(filepath.Join(s.Dir, "log", "journal.jsonl"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("open journal: %w", err)
	}
	defer func() { _ = f.Close() }()

	var entries []JournalEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e JournalEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("parse journal line: %w", err)
		}
		entries = append(entries, e)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan journal: %w", err)
	}
	return entries, nil
}

func validateSessionID(id string) error {
	if id == "" || len(id) > 128 {
		return fmt.Errorf("%w: empty or too long", ErrInvalidSessionID)
	}
	for _, r := range id {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if !ok {
			return fmt.Errorf("%w: %q", ErrInvalidSessionID, id)
		}
	}
	return nil
}

func newSessionID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate session id: %w", err)
	}
	return fmt.Sprintf("sess_%d_%s", time.Now().UTC().Unix(), hex.EncodeToString(b[:])), nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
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
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		// Skip Unix domain sockets or special files when forking.
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
