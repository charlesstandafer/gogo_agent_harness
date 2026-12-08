package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/config"
)

func TestStoreLifecycle(t *testing.T) {
	t.Parallel()

	fixedNow := func() time.Time { return time.Date(2026, 12, 7, 21, 45, 0, 0, time.UTC) }
	dir := filepath.Join(t.TempDir(), ".gogo")

	store, err := config.NewStore(dir, config.WithClock(fixedNow))
	if err != nil {
		t.Fatalf("NewStore(%q) error = %v", dir, err)
	}

	// Missing config.json returns initialized default config without error.
	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("Load() on missing file error = %v", err)
	}
	if cfg.ACPInstalls == nil || len(cfg.ACPInstalls) != 0 {
		t.Fatalf("Load() ACPInstalls = %#v, want empty non-nil map", cfg.ACPInstalls)
	}

	// LoadOrInit creates config.json on first launch.
	cfg, err = store.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit() error = %v", err)
	}
	if _, err := os.Stat(store.Path()); err != nil {
		t.Fatalf("config file not created at %s: %v", store.Path(), err)
	}

	// Record first install: sets path, timestamp, and auto-selects DefaultACP.
	cfg, err = store.RecordInstall("antigravity", config.ACPInstall{
		Path:    `C:\Users\kelso\.gemini\bin\agy.exe`,
		Args:    []string{"acp"},
		Version: "1.5.25",
		Method:  "binary",
	})
	if err != nil {
		t.Fatalf("RecordInstall(antigravity) error = %v", err)
	}
	if cfg.DefaultACP != "antigravity" {
		t.Errorf("DefaultACP = %q, want %q", cfg.DefaultACP, "antigravity")
	}
	gotInst, ok := cfg.ACPInstalls["antigravity"]
	if !ok {
		t.Fatalf("ACPInstalls missing antigravity: %#v", cfg.ACPInstalls)
	}
	if gotInst.Path != `C:\Users\kelso\.gemini\bin\agy.exe` {
		t.Errorf("ACPInstalls[antigravity].Path = %q, want %q", gotInst.Path, `C:\Users\kelso\.gemini\bin\agy.exe`)
	}
	if gotInst.InstalledAt != "2026-12-07T21:45:00Z" {
		t.Errorf("ACPInstalls[antigravity].InstalledAt = %q, want %q", gotInst.InstalledAt, "2026-12-07T21:45:00Z")
	}

	// Record second install: preserves existing DefaultACP.
	cfg, err = store.RecordInstall("claude-code", config.ACPInstall{
		Path:   `C:\Users\kelso\.gogo\bin\claude-code.exe`,
		Method: "binary",
	})
	if err != nil {
		t.Fatalf("RecordInstall(claude-code) error = %v", err)
	}
	if cfg.DefaultACP != "antigravity" {
		t.Errorf("DefaultACP after second install = %q, want %q", cfg.DefaultACP, "antigravity")
	}
	if len(cfg.ACPInstalls) != 2 {
		t.Errorf("len(ACPInstalls) = %d, want 2", len(cfg.ACPInstalls))
	}

	// Update DefaultACP and DefaultModel and verify reload from disk.
	if _, err := store.SetDefaultACP("claude-code"); err != nil {
		t.Fatalf("SetDefaultACP() error = %v", err)
	}
	if _, err := store.SetDefaultModel("gemini-4-hydrogen", "low"); err != nil {
		t.Fatalf("SetDefaultModel() error = %v", err)
	}

	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load() after updates error = %v", err)
	}
	if reloaded.DefaultACP != "claude-code" {
		t.Errorf("reloaded.DefaultACP = %q, want %q", reloaded.DefaultACP, "claude-code")
	}
	if reloaded.DefaultModel != "gemini-4-hydrogen" {
		t.Errorf("reloaded.DefaultModel = %q, want %q", reloaded.DefaultModel, "gemini-4-hydrogen")
	}
	if reloaded.DefaultEffort != "low" {
		t.Errorf("reloaded.DefaultEffort = %q, want %q", reloaded.DefaultEffort, "low")
	}
}

func TestStoreValidationErrors(t *testing.T) {
	t.Parallel()

	if _, err := config.NewStore("   "); err == nil {
		t.Error("NewStore(blank) error = nil, want non-nil error")
	}

	store, err := config.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if _, err := store.RecordInstall("", config.ACPInstall{Path: "/bin/a"}); err == nil {
		t.Error("RecordInstall(empty agentID) error = nil, want non-nil error")
	}
	if _, err := store.RecordInstall("a", config.ACPInstall{Path: ""}); err == nil {
		t.Error("RecordInstall(empty path) error = nil, want non-nil error")
	}
}
