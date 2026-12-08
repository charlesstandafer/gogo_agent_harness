package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	skillFrontMatterMaxBytes = 8000
	instructionMaxChars      = 40000
)

// Skill describes a discovered Agent Skills entry (SKILL.md).
type Skill struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	Path            string `json:"path"`
	ModelInvocation bool   `json:"modelInvocation"`
}

// ParseFrontMatter extracts top-level `key: value` pairs between `---` lines.
func ParseFrontMatter(text string) map[string]string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return map[string]string{}
	}

	out := make(map[string]string)
	var activeKey string
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if activeKey != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				out[activeKey] = strings.TrimSpace(out[activeKey] + " " + trimmed)
			}
			continue
		}
		activeKey = ""
		name, val, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		activeKey = name
		val = strings.TrimSpace(val)
		switch val {
		case ">", "|", ">-", "|-":
			out[activeKey] = ""
		default:
			out[activeKey] = strings.Trim(val, `"'`)
		}
	}
	return out
}

// DiscoverSkills scans .agents/skills, .noharness/skills, and .freehand/skills
// under workdir when includeProject is true.
func DiscoverSkills(workdir string, includeProject bool) []Skill {
	if !includeProject || strings.TrimSpace(workdir) == "" {
		return nil
	}
	absWork, err := filepath.Abs(workdir)
	if err != nil {
		return nil
	}
	dirs := []string{
		filepath.Join(absWork, ".agents", "skills"),
		filepath.Join(absWork, ".noharness", "skills"),
		filepath.Join(absWork, ".freehand", "skills"),
	}

	found := make(map[string]Skill)
	for _, root := range dirs {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			skillPath := filepath.Join(root, entry.Name(), "SKILL.md")
			head, err := readPrefix(skillPath, skillFrontMatterMaxBytes)
			if err != nil {
				continue
			}
			meta := ParseFrontMatter(head)
			name := meta["name"]
			if name == "" {
				name = entry.Name()
			}
			desc := strings.Join(strings.Fields(meta["description"]), " ")
			allowModel := !isDisabled(meta["disable-model-invocation"])
			found[name] = Skill{
				Name:            name,
				Description:     desc,
				Path:            skillPath,
				ModelInvocation: allowModel,
			}
		}
	}
	if len(found) == 0 {
		return nil
	}
	out := make([]Skill, 0, len(found))
	for _, s := range found {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// FindInstructionFiles returns AGENTS.md (falling back to CLAUDE.md) in workdir
// when includeProject is true.
func FindInstructionFiles(workdir string, includeProject bool) []string {
	if !includeProject || strings.TrimSpace(workdir) == "" {
		return nil
	}
	absWork, err := filepath.Abs(workdir)
	if err != nil {
		return nil
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		p := filepath.Join(absWork, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return []string{p}
		}
	}
	return nil
}

// ExpandSkillCommand expands a leading `/<skill-name> <args>` into the
// FreeHand skill-invocation message.
func ExpandSkillCommand(input string, skills []Skill) (string, bool) {
	trimmed := strings.TrimSpace(input)
	if !strings.HasPrefix(trimmed, "/") {
		return "", false
	}
	head, rest, _ := strings.Cut(trimmed, " ")
	name := strings.ToLower(strings.TrimPrefix(head, "/"))
	args := strings.TrimSpace(rest)

	for _, s := range skills {
		if strings.ToLower(s.Name) == name {
			msg := fmt.Sprintf("Use the `%s` skill: read %s first and follow it.", s.Name, s.Path)
			if args != "" {
				msg += "\n\n" + args
			}
			return msg, true
		}
	}
	return "", false
}

// BuildContextBlock constructs a FreeHand-style <context> block containing
// <environment>, <project_instructions>, and a lazy <skills> index.
func BuildContextBlock(workdir string, instructionFiles []string, skills []Skill) string {
	var parts []string
	env := strings.Join([]string{
		fmt.Sprintf("cwd: %s", workdir),
		fmt.Sprintf("os: %s (%s)", runtime.GOOS, runtime.GOARCH),
		fmt.Sprintf("date: %s", time.Now().Format("2006-01-02")),
	}, "\n")
	parts = append(parts, fmt.Sprintf("<environment>\n%s\n</environment>", env))

	for _, p := range instructionFiles {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(raw))
		if text == "" {
			continue
		}
		if len(text) > instructionMaxChars {
			text = text[:instructionMaxChars] + fmt.Sprintf("\n…[truncated; full file: %s]", p)
		}
		parts = append(parts, fmt.Sprintf("<project_instructions path=%q>\n%s\n</project_instructions>", p, text))
	}

	var rows []string
	for _, s := range skills {
		if !s.ModelInvocation {
			continue
		}
		rows = append(rows, fmt.Sprintf("- %s: %s (%s)", s.Name, s.Description, s.Path))
	}
	if len(rows) > 0 {
		parts = append(parts, "<skills>\nInstructions the person keeps for particular kinds of task, one file each. Read a "+
			"file when your task matches its description.\n"+strings.Join(rows, "\n")+"\n</skills>")
	}

	return "<context>\n" + strings.Join(parts, "\n") + "\n</context>\n\n"
}

func readPrefix(path string, maxBytes int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func isDisabled(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "yes", "1":
		return true
	default:
		return false
	}
}
