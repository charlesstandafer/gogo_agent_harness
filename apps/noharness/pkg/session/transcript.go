package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrInvalidTranscript is returned when an edited transcript.json is malformed.
var ErrInvalidTranscript = errors.New("invalid transcript json")

// TranscriptDoc is the on-disk envelope for transcript.json.
type TranscriptDoc struct {
	Items []Item `json:"items"`
}

// EditReport summarizes an adopted model edit to transcript.json.
type EditReport struct {
	ItemsBefore int
	ItemsAfter  int
	TailKept    int
	BytesBefore int
	BytesAfter  int
}

// Transcript manages the model-editable transcript.json file with SHA-256
// change detection, mid-turn tail preservation, and last-good rollback.
type Transcript struct {
	path         string
	lastGoodPath string
	items        []Item
	lastSHA      string
	savedLen     int
	savedBytes   int
	editPending  bool
}

// NewTranscript creates a Transcript tracker bound to a session directory.
func NewTranscript(sessionDir string) *Transcript {
	return &Transcript{
		path:         filepath.Join(sessionDir, "transcript.json"),
		lastGoodPath: filepath.Join(sessionDir, ".state", "transcript.last_good.json"),
	}
}

// Path returns the absolute path to transcript.json.
func (t *Transcript) Path() string {
	return t.path
}

// Items returns a defensive copy of the current transcript items.
func (t *Transcript) Items() []Item {
	return CloneItems(t.items)
}

// Len returns the number of items currently in memory.
func (t *Transcript) Len() int {
	return len(t.items)
}

// EditPending reports whether the current in-memory transcript contains an
// unverified model edit that has not yet been accepted by the provider API.
func (t *Transcript) EditPending() bool {
	return t.editPending
}

// MarkAccepted clears the pending-edit flag once the provider accepts a call.
func (t *Transcript) MarkAccepted() {
	t.editPending = false
}

// Append adds one or more items to the in-memory transcript.
func (t *Transcript) Append(items ...Item) {
	for _, it := range items {
		t.items = append(t.items, CloneItem(it))
	}
}

// Save writes transcript.json atomically and updates hash/length checkpoints.
// When markGood is true, it also writes .state/transcript.last_good.json.
func (t *Transcript) Save(markGood bool) error {
	doc := TranscriptDoc{Items: t.items}
	if doc.Items == nil {
		doc.Items = []Item{}
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal transcript: %w", err)
	}
	raw = append(raw, '\n')

	if err := writeFileAtomic(t.path, raw, 0o600); err != nil {
		return fmt.Errorf("write transcript: %w", err)
	}
	t.lastSHA = sha256Hex(raw)
	t.savedLen = len(t.items)
	t.savedBytes = len(raw)

	if markGood {
		if err := writeFileAtomic(t.lastGoodPath, raw, 0o600); err != nil {
			return fmt.Errorf("write last_good transcript: %w", err)
		}
	}
	return nil
}

// Load reads transcript.json from disk into memory without marking it as a
// model edit. If the file does not exist, the transcript remains empty.
func (t *Transcript) Load() error {
	raw, err := os.ReadFile(t.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read transcript: %w", err)
	}
	items, err := parseTranscriptBytes(raw)
	if err != nil {
		return err
	}
	t.items = items
	t.lastSHA = sha256Hex(raw)
	t.savedLen = len(items)
	t.savedBytes = len(raw)
	t.editPending = false
	return nil
}

// LoadIfEdited checks whether transcript.json was modified on disk since the
// last Save. If edited and valid, it adopts the edited items while preserving
// any in-memory tail items appended after the last Save (mid-turn edits).
// Returns (report, true, nil) when an edit was adopted.
func (t *Transcript) LoadIfEdited() (*EditReport, bool, error) {
	raw, err := os.ReadFile(t.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read transcript: %w", err)
	}
	sum := sha256Hex(raw)
	if sum == t.lastSHA {
		return nil, false, nil
	}

	parsed, err := parseTranscriptBytes(raw)
	if err != nil {
		// Record the hash so we don't repeatedly re-report the same broken edit.
		t.lastSHA = sum
		return nil, false, fmt.Errorf("%w: %v", ErrInvalidTranscript, err)
	}

	before := t.savedLen
	var tail []Item
	if t.savedLen < len(t.items) {
		tail = CloneItems(t.items[t.savedLen:])
	}

	merged := make([]Item, 0, len(parsed)+len(tail))
	merged = append(merged, parsed...)
	merged = append(merged, tail...)

	report := &EditReport{
		ItemsBefore: before,
		ItemsAfter:  len(parsed),
		TailKept:    len(tail),
		BytesBefore: t.savedBytes,
		BytesAfter:  len(raw),
	}

	t.items = merged
	t.lastSHA = sum
	t.savedLen = len(parsed)
	t.savedBytes = len(raw)
	t.editPending = true
	return report, true, nil
}

// RestoreLastGood reverts the in-memory and on-disk transcript to
// .state/transcript.last_good.json.
func (t *Transcript) RestoreLastGood() (bool, error) {
	raw, err := os.ReadFile(t.lastGoodPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("read last_good transcript: %w", err)
	}
	items, err := parseTranscriptBytes(raw)
	if err != nil {
		return false, fmt.Errorf("parse last_good transcript: %w", err)
	}
	t.items = items
	t.editPending = false
	if err := t.Save(false); err != nil {
		return false, err
	}
	return true, nil
}

// TruncateMiddle shortens text exceeding limit characters by keeping head and
// tail halves and inserting a marker referencing fullPath when non-empty.
func TruncateMiddle(text string, limit int, fullPath string) string {
	if limit <= 0 || len(text) <= limit {
		return text
	}
	half := limit / 2
	omitted := len(text) - limit
	marker := fmt.Sprintf("\n... [%d chars omitted] ...\n", omitted)
	if fullPath != "" {
		marker = fmt.Sprintf("\n... [%d chars omitted; full output saved to %s] ...\n", omitted, fullPath)
	}
	return text[:half] + marker + text[len(text)-half:]
}

func parseTranscriptBytes(raw []byte) ([]Item, error) {
	var envelope struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Items != nil {
		return envelope.Items, nil
	}
	var bare []Item
	if err := json.Unmarshal(raw, &bare); err == nil && bare != nil {
		return bare, nil
	}
	return nil, errors.New(`expected {"items": [{...}, ...]} or [{...}, ...]`)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
