package session_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
)

func TestStoreLifecycle(t *testing.T) {
	t.Parallel()

	store, err := session.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	cfg := session.DefaultConfig("/workspace")
	sess, err := store.Create(cfg)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := sess.AppendJournal("user", map[string]any{"text": "hello"}); err != nil {
		t.Fatalf("AppendJournal() error = %v", err)
	}
	if err := sess.AppendJournal("assistant", map[string]any{"text": "hi"}); err != nil {
		t.Fatalf("AppendJournal() error = %v", err)
	}

	reopened, err := store.Open(sess.ID)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	entries, err := reopened.ReadJournal()
	if err != nil {
		t.Fatalf("ReadJournal() error = %v", err)
	}
	if len(entries) != 2 || entries[0].Kind != "user" || entries[1].Kind != "assistant" {
		t.Fatalf("unexpected journal entries: %+v", entries)
	}

	forked, err := store.Fork(sess.ID)
	if err != nil {
		t.Fatalf("Fork() error = %v", err)
	}
	if forked.ID == sess.ID {
		t.Fatalf("Fork() returned same session ID %q", forked.ID)
	}
	forkEntries, err := forked.ReadJournal()
	if err != nil {
		t.Fatalf("fork ReadJournal() error = %v", err)
	}
	if len(forkEntries) != 2 {
		t.Fatalf("forked journal len = %d, want 2", len(forkEntries))
	}

	listed, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("List() len = %d, want 2", len(listed))
	}

	if err := store.Delete(sess.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := store.Open(sess.ID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("Open(deleted) err = %v, want ErrSessionNotFound", err)
	}
}

func TestTranscriptEditAdoptionAndRollback(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	tr := session.NewTranscript(dir)
	tr.Append(
		session.Item{"role": "user", "content": "msg 1"},
		session.Item{"role": "assistant", "content": "reply 1"},
	)
	if err := tr.Save(true); err != nil {
		t.Fatalf("Save(true) error = %v", err)
	}

	// Simulate an in-flight mid-turn item appended after Save.
	tr.Append(session.Item{"role": "tool", "content": "current-turn-output"})

	// Model edits transcript.json on disk to prune item 0.
	edited := session.TranscriptDoc{
		Items: []session.Item{{"role": "assistant", "content": "summary of turn 1"}},
	}
	raw, err := json.MarshalIndent(edited, "", "  ")
	if err != nil {
		t.Fatalf("marshal edited: %v", err)
	}
	if err := os.WriteFile(tr.Path(), raw, 0o600); err != nil {
		t.Fatalf("write edited transcript: %v", err)
	}

	report, adopted, err := tr.LoadIfEdited()
	if err != nil {
		t.Fatalf("LoadIfEdited() error = %v", err)
	}
	if !adopted {
		t.Fatal("LoadIfEdited() adopted = false, want true")
	}
	if report.ItemsBefore != 2 || report.ItemsAfter != 1 || report.TailKept != 1 {
		t.Fatalf("unexpected EditReport: %+v", report)
	}
	if !tr.EditPending() {
		t.Fatal("EditPending() = false, want true")
	}
	items := tr.Items()
	if len(items) != 2 || items[1]["content"] != "current-turn-output" {
		t.Fatalf("tail item was not preserved: %+v", items)
	}

	// Simulate provider rejecting the edited transcript -> rollback to last_good.
	restored, err := tr.RestoreLastGood()
	if err != nil {
		t.Fatalf("RestoreLastGood() error = %v", err)
	}
	if !restored {
		t.Fatal("RestoreLastGood() = false, want true")
	}
	if tr.EditPending() {
		t.Fatal("EditPending() = true after restore, want false")
	}
	if tr.Len() != 2 || tr.Items()[0]["content"] != "msg 1" {
		t.Fatalf("unexpected restored items: %+v", tr.Items())
	}
}

func TestTruncateMiddle(t *testing.T) {
	t.Parallel()

	text := strings.Repeat("a", 50) + strings.Repeat("z", 50)
	got := session.TruncateMiddle(text, 20, "/tmp/out.txt")
	if !strings.HasPrefix(got, "aaaaaaaaaa") || !strings.HasSuffix(got, "zzzzzzzzzz") {
		t.Fatalf("unexpected truncation boundaries: %q", got)
	}
	if !strings.Contains(got, "/tmp/out.txt") {
		t.Fatalf("expected full output path in marker, got %q", got)
	}
}
