package session_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/noharness/pkg/session"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("os.MkdirAll(%q) error = %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v", path, err)
	}
}

func TestParseFrontMatter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  map[string]string
	}{
		{
			name:  "basic key values and quotes",
			input: "---\nname: \"release\"\ndescription: 'Cut a release.'\n---\nbody\n",
			want:  map[string]string{"name": "release", "description": "Cut a release."},
		},
		{
			name:  "multiline folded description and comment",
			input: "---\n# comment\nname: go-testing\ndescription: >\n  Write table-driven\n  Go tests.\ndisable-model-invocation: true\n---\n# Body",
			want: map[string]string{
				"name":                     "go-testing",
				"description":              "Write table-driven Go tests.",
				"disable-model-invocation": "true",
			},
		},
		{
			name:  "crlf line endings",
			input: "---\r\nname: win-skill\r\ndescription: Works on Windows.\r\n---\r\nbody",
			want:  map[string]string{"name": "win-skill", "description": "Works on Windows."},
		},
		{
			name:  "no frontmatter",
			input: "# Plain Markdown\nNo frontmatter here.",
			want:  map[string]string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := session.ParseFrontMatter(tc.input)
			if len(got) != len(tc.want) {
				t.Fatalf("ParseFrontMatter(%q) len = %d, want %d (got=%v)", tc.name, len(got), len(tc.want), got)
			}
			for k, wantVal := range tc.want {
				if gotVal := got[k]; gotVal != wantVal {
					t.Errorf("ParseFrontMatter(%q)[%q] = %q, want %q", tc.name, k, gotVal, wantVal)
				}
			}
		})
	}
}

func TestDiscoverSkillsPrecedenceAndTrust(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	work := t.TempDir()

	writeTestFile(t, filepath.Join(home, "skills", "shared", "SKILL.md"),
		"---\nname: shared\ndescription: User version.\n---\nuser body\n")
	writeTestFile(t, filepath.Join(home, "skills", "user-only", "SKILL.md"),
		"---\ndescription: Falls back to folder name.\n---\nbody\n")
	writeTestFile(t, filepath.Join(work, ".agents", "skills", "shared", "SKILL.md"),
		"---\nname: shared\ndescription: Project override.\n---\nproject body\n")
	writeTestFile(t, filepath.Join(work, ".freehand", "skills", "manual-only", "SKILL.md"),
		"---\nname: manual-only\ndescription: Slash only skill.\ndisable-model-invocation: true\n---\nbody\n")

	// Untrusted: only user-global skills are discovered.
	untrusted := session.DiscoverSkills(home, work, false)
	if len(untrusted) != 2 {
		t.Fatalf("DiscoverSkills(includeProject=false) len = %d, want 2 (got=%+v)", len(untrusted), untrusted)
	}
	if untrusted[0].Name != "shared" || untrusted[0].Description != "User version." {
		t.Errorf("DiscoverSkills(includeProject=false)[0] = %+v, want shared/User version.", untrusted[0])
	}
	if untrusted[1].Name != "user-only" || !untrusted[1].ModelInvocation {
		t.Errorf("DiscoverSkills(includeProject=false)[1] = %+v, want user-only with ModelInvocation=true", untrusted[1])
	}

	// Trusted: project overrides user, and disable-model-invocation is preserved.
	trusted := session.DiscoverSkills(home, work, true)
	if len(trusted) != 3 {
		t.Fatalf("DiscoverSkills(includeProject=true) len = %d, want 3 (got=%+v)", len(trusted), trusted)
	}
	byName := make(map[string]session.Skill, len(trusted))
	for _, s := range trusted {
		byName[s.Name] = s
	}
	if got := byName["shared"].Description; got != "Project override." {
		t.Errorf("DiscoverSkills(trusted)[shared].Description = %q, want %q", got, "Project override.")
	}
	if got := byName["manual-only"].ModelInvocation; got {
		t.Errorf("DiscoverSkills(trusted)[manual-only].ModelInvocation = %v, want false", got)
	}
}

func TestBuildContextBlock(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	work := t.TempDir()

	writeTestFile(t, filepath.Join(home, "AGENTS.md"), "Always be concise.")
	writeTestFile(t, filepath.Join(work, "AGENTS.md"), "Use gofmt and table tests.")
	writeTestFile(t, filepath.Join(work, "CLAUDE.md"), "Ignored when AGENTS.md exists.")
	writeTestFile(t, filepath.Join(work, ".agents", "skills", "lint", "SKILL.md"),
		"---\nname: lint\ndescription: Run golangci-lint.\n---\nsteps\n")
	writeTestFile(t, filepath.Join(work, ".agents", "skills", "secret", "SKILL.md"),
		"---\nname: secret\ndescription: Hidden from model.\ndisable-model-invocation: yes\n---\nsteps\n")

	fixedNow := func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) }

	trustedBlock := session.BuildContextBlock(session.ContextOptions{
		HomeDir:        home,
		Workdir:        work,
		IncludeProject: true,
		MCPServerNames: []string{"files", "docs"},
		Now:            fixedNow,
	})

	wantContains := []string{
		"<context>",
		"<environment>",
		"date: 2026-12-07",
		"<user_instructions path=",
		"Always be concise.",
		"<project_instructions path=",
		"Use gofmt and table tests.",
		"<skills>",
		"- lint: Run golangci-lint.",
		"<mcp>",
		"files, docs",
		"</context>",
	}
	for _, want := range wantContains {
		if !strings.Contains(trustedBlock, want) {
			t.Errorf("BuildContextBlock(trusted) missing %q in:\n%s", want, trustedBlock)
		}
	}
	for _, forbidden := range []string{"Ignored when AGENTS.md exists.", "Hidden from model."} {
		if strings.Contains(trustedBlock, forbidden) {
			t.Errorf("BuildContextBlock(trusted) unexpectedly contained %q", forbidden)
		}
	}

	// Untrusted excludes project_instructions and project skills.
	untrustedBlock := session.BuildContextBlock(session.ContextOptions{
		HomeDir:        home,
		Workdir:        work,
		IncludeProject: false,
		Now:            fixedNow,
	})
	if strings.Contains(untrustedBlock, "<project_instructions") || strings.Contains(untrustedBlock, "<skills>") {
		t.Errorf("BuildContextBlock(untrusted) leaked project context:\n%s", untrustedBlock)
	}
	if !strings.Contains(untrustedBlock, "Always be concise.") {
		t.Errorf("BuildContextBlock(untrusted) missing user_instructions:\n%s", untrustedBlock)
	}

	// StripContextBlock recovers the user's message.
	stripped := session.StripContextBlock(trustedBlock + "fix the build")
	if stripped != "fix the build" {
		t.Errorf("StripContextBlock() = %q, want %q", stripped, "fix the build")
	}
}

func TestExpandCommand(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	work := t.TempDir()

	writeTestFile(t, filepath.Join(work, ".agents", "skills", "release", "SKILL.md"),
		"---\nname: release\ndescription: Cut a release.\ndisable-model-invocation: true\n---\n1. Tag\n")
	writeTestFile(t, filepath.Join(home, "commands", "fix-issue.md"),
		"---\ndescription: Fix a GitHub issue\n---\nInvestigate and fix issue #$ARGUMENTS.\n")
	writeTestFile(t, filepath.Join(work, ".noharness", "commands", "greet.md"),
		"# Say hello\nGreet the user warmly.")

	tests := []struct {
		name           string
		input          string
		includeProject bool
		reserved       []string
		wantOK         bool
		wantContains   string
	}{
		{
			name:           "builtin init",
			input:          "/init focus on tests",
			includeProject: false,
			wantOK:         true,
			wantContains:   "write an AGENTS.md",
		},
		{
			name:           "skill slash command works even with disable-model-invocation",
			input:          "/release v1.2.3",
			includeProject: true,
			wantOK:         true,
			wantContains:   "Use the `release` skill: read ",
		},
		{
			name:           "project skill blocked when untrusted",
			input:          "/release v1.2.3",
			includeProject: false,
			wantOK:         false,
		},
		{
			name:           "user file command with $ARGUMENTS",
			input:          "/fix-issue 42",
			includeProject: false,
			wantOK:         true,
			wantContains:   "Investigate and fix issue #42.",
		},
		{
			name:           "project file command without $ARGUMENTS appends args",
			input:          "/greet Alice",
			includeProject: true,
			wantOK:         true,
			wantContains:   "Greet the user warmly.\n\nAlice",
		},
		{
			name:           "reserved command is skipped",
			input:          "/init",
			includeProject: false,
			reserved:       []string{"/init"},
			wantOK:         false,
		},
		{
			name:           "plain message is not expanded",
			input:          "hello world",
			includeProject: true,
			wantOK:         false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := session.ExpandCommand(home, work, tc.input, tc.includeProject, tc.reserved)
			if ok != tc.wantOK {
				t.Fatalf("ExpandCommand(%q) ok = %v, want %v (got=%q)", tc.input, ok, tc.wantOK, got)
			}
			if tc.wantOK && !strings.Contains(got, tc.wantContains) {
				t.Errorf("ExpandCommand(%q) = %q, want substring %q", tc.input, got, tc.wantContains)
			}
		})
	}
}
