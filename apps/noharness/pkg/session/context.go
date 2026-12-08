package session

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// DefaultMaxInstructionChars matches FreeHand's per-file cap for AGENTS.md.
	DefaultMaxInstructionChars = 40000
	gitTimeout                 = 5 * time.Second
)

var projectInstructionNames = []string{"AGENTS.md", "CLAUDE.md"}

// ContextOptions configures the first-message <context> block built for a session.
type ContextOptions struct {
	// HomeDir is the user's noharness home (e.g. ~/.noharness) containing
	// AGENTS.md and skills/. Leave empty to omit user-level instructions/skills.
	HomeDir string
	// Workdir is the session's working directory.
	Workdir string
	// IncludeProject controls whether repository AGENTS.md/CLAUDE.md files and
	// project skills are included (FreeHand trust boundary).
	IncludeProject bool
	// MaxInstructionChars caps each instruction file's included characters.
	// Optional; defaults to DefaultMaxInstructionChars (40000).
	MaxInstructionChars int
	// MCPServerNames lists session-scoped MCP servers reachable via `noharness mcp`.
	MCPServerNames []string
	// MCPCommand is the shell command prefix shown in the <mcp> note.
	// Optional; defaults to "noharness mcp".
	MCPCommand string
	// Now returns the current time for the date field. Optional; defaults to time.Now.
	Now func() time.Time
}

// GitRoot returns the top-level Git repository directory containing workdir,
// or "" if workdir is not inside a Git repository. It disables core.fsmonitor
// so untrusted repositories cannot execute hooks during discovery.
func GitRoot(workdir string) string {
	if strings.TrimSpace(workdir) == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false", "rev-parse", "--show-toplevel")
	cmd.Dir = workdir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return ""
	}
	return filepath.Clean(root)
}

// UserInstructionFile returns the path to <homeDir>/AGENTS.md if it exists as a
// regular file, or "" otherwise.
func UserInstructionFile(homeDir string) string {
	if strings.TrimSpace(homeDir) == "" {
		return ""
	}
	p := filepath.Join(homeDir, "AGENTS.md")
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return ""
	}
	return p
}

// ProjectInstructionFiles returns AGENTS.md (falling back to CLAUDE.md per
// directory) from the Git repository root down to workdir, outermost first.
func ProjectInstructionFiles(workdir string) []string {
	if strings.TrimSpace(workdir) == "" {
		return nil
	}
	absWorkdir, err := filepath.Abs(workdir)
	if err != nil {
		return nil
	}
	root := GitRoot(absWorkdir)
	if root == "" {
		root = absWorkdir
	}

	dirs := walkDirsFromRoot(root, absWorkdir)
	var found []string
	for _, dir := range dirs {
		for _, name := range projectInstructionNames {
			p := filepath.Join(dir, name)
			info, err := os.Stat(p)
			if err == nil && !info.IsDir() {
				found = append(found, p)
				break
			}
		}
	}
	return found
}

// EnvironmentSummary formats the <environment> section matching FreeHand's layout.
func EnvironmentSummary(workdir string, nowFn func() time.Time) string {
	if nowFn == nil {
		nowFn = time.Now
	}
	shellName := "sh"
	if s := os.Getenv("SHELL"); s != "" {
		shellName = filepath.Base(s)
	}
	lines := []string{
		fmt.Sprintf("cwd: %s", workdir),
		fmt.Sprintf("os: %s (%s)", runtime.GOOS, runtime.GOARCH),
		fmt.Sprintf("shell: %s (commands run in bash -lc)", shellName),
		fmt.Sprintf("date: %s", nowFn().Format("2006-01-02")),
	}
	if root := GitRoot(workdir); root != "" {
		lines = append(lines, fmt.Sprintf("git repository: %s", root))
	}
	return strings.Join(lines, "\n")
}

// BuildContextBlock constructs the FreeHand-style <context> block prepended
// once to the first user message of a session. Sections with no entries
// (instructions, skills, MCP servers) are omitted so minimal sessions stay lean.
func BuildContextBlock(opts ContextOptions) string {
	maxChars := opts.MaxInstructionChars
	if maxChars <= 0 {
		maxChars = DefaultMaxInstructionChars
	}

	var parts []string
	parts = append(parts, fmt.Sprintf("<environment>\n%s\n</environment>", EnvironmentSummary(opts.Workdir, opts.Now)))

	if userFile := UserInstructionFile(opts.HomeDir); userFile != "" {
		if block := formatInstructionBlock("user_instructions", userFile, maxChars); block != "" {
			parts = append(parts, block)
		}
	}
	if opts.IncludeProject {
		for _, projFile := range ProjectInstructionFiles(opts.Workdir) {
			if block := formatInstructionBlock("project_instructions", projFile, maxChars); block != "" {
				parts = append(parts, block)
			}
		}
	}

	if skillsBlock := formatSkillsBlock(DiscoverSkills(opts.HomeDir, opts.Workdir, opts.IncludeProject)); skillsBlock != "" {
		parts = append(parts, skillsBlock)
	}
	if mcpBlock := formatMCPBlock(opts.MCPServerNames, opts.MCPCommand); mcpBlock != "" {
		parts = append(parts, mcpBlock)
	}

	return "<context>\n" + strings.Join(parts, "\n") + "\n</context>\n\n"
}

// StripContextBlock removes a leading <context>...</context> prefix from text.
func StripContextBlock(text string) string {
	idx := strings.LastIndex(text, "</context>")
	if idx < 0 {
		return text
	}
	return strings.TrimSpace(text[idx+len("</context>"):])
}

func formatInstructionBlock(tag, path string, maxChars int) string {
	raw, err := os.ReadFile(path) // #nosec G304 -- path resolved from trusted user/project roots
	if err != nil {
		return ""
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if len(runes) > maxChars {
		text = string(runes[:maxChars]) + fmt.Sprintf("\n…[truncated; full file: %s]", path)
	}
	return fmt.Sprintf("<%s path=%q>\n%s\n</%s>", tag, path, text, tag)
}

func formatSkillsBlock(skills []Skill) string {
	var rows []string
	for _, s := range skills {
		if !s.ModelInvocation {
			continue
		}
		rows = append(rows, fmt.Sprintf("- %s: %s (%s)", s.Name, s.Description, s.Path))
	}
	if len(rows) == 0 {
		return ""
	}
	return "<skills>\nInstructions the person keeps for particular kinds of task, one file each. Read a " +
		"file when your task matches its description.\n" + strings.Join(rows, "\n") + "\n</skills>"
}

func formatMCPBlock(names []string, cmd string) string {
	if len(names) == 0 {
		return ""
	}
	if strings.TrimSpace(cmd) == "" {
		cmd = "noharness mcp"
	}
	return fmt.Sprintf("<mcp>\nMCP servers available via bash: %s. Use `%s list` to list servers and `%s call <server> <method> [json_params]` to call a tool.\n</mcp>",
		strings.Join(names, ", "), cmd, cmd)
}

func projectRoots(workdir string) []string {
	absWorkdir, err := filepath.Abs(workdir)
	if err != nil {
		return []string{workdir}
	}
	root := GitRoot(absWorkdir)
	if root == "" || samePath(root, absWorkdir) {
		return []string{absWorkdir}
	}
	return []string{root, absWorkdir}
}

func walkDirsFromRoot(root, target string) []string {
	var rev []string
	cur := filepath.Clean(target)
	cleanRoot := filepath.Clean(root)
	for {
		rev = append(rev, cur)
		if samePath(cur, cleanRoot) {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			// Target was not under root; fall back to target only.
			return []string{filepath.Clean(target)}
		}
		cur = parent
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func samePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}
