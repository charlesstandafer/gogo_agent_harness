package session

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	skillFrontMatterMaxBytes = 8000
	skillDescriptionMaxChars = 500
)

// Skill describes a discovered Agent Skills entry (a directory containing SKILL.md).
type Skill struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	Path            string `json:"path"`
	ModelInvocation bool   `json:"model_invocation"`
}

// ParseFrontMatter extracts top-level `key: value` pairs between opening and
// closing `---` lines of a SKILL.md or command Markdown file. Values may be
// quoted or span indented continuation lines after `>` or `|`.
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
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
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

// SkillDirs returns the ordered list of directories searched for `*/SKILL.md`.
// The user's home skills directory is always searched first; when includeProject
// is true (trusted folder), repository-root and working-directory skill folders
// are appended so project skills override user skills of the same name.
func SkillDirs(homeDir, workdir string, includeProject bool) []string {
	var dirs []string
	if strings.TrimSpace(homeDir) != "" {
		dirs = append(dirs, filepath.Join(homeDir, "skills"))
	}
	if !includeProject || strings.TrimSpace(workdir) == "" {
		return dirs
	}

	for _, base := range projectRoots(workdir) {
		dirs = append(dirs,
			filepath.Join(base, ".agents", "skills"),
			filepath.Join(base, ".noharness", "skills"),
			filepath.Join(base, ".freehand", "skills"),
		)
	}
	return dirs
}

// DiscoverSkills scans SkillDirs for `*/SKILL.md` files, parsing each file's
// frontmatter. When multiple directories define a skill with the same name,
// later directories override earlier ones (project overrides user).
func DiscoverSkills(homeDir, workdir string, includeProject bool) []Skill {
	found := make(map[string]Skill)
	for _, root := range SkillDirs(homeDir, workdir, includeProject) {
		scanSkillDir(root, found)
	}
	if len(found) == 0 {
		return nil
	}

	out := make([]Skill, 0, len(found))
	for _, s := range found {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func scanSkillDir(root string, found map[string]Skill) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillFile := filepath.Join(root, entry.Name(), "SKILL.md")
		head, err := readFilePrefix(skillFile, skillFrontMatterMaxBytes)
		if err != nil {
			continue
		}
		meta := ParseFrontMatter(head)
		name := meta["name"]
		if name == "" {
			name = entry.Name()
		}
		found[name] = Skill{
			Name:            name,
			Description:     clipRunes(collapseWhitespace(meta["description"]), skillDescriptionMaxChars),
			Path:            skillFile,
			ModelInvocation: modelInvocationAllowed(meta["disable-model-invocation"]),
		}
	}
}

func modelInvocationAllowed(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "true", "yes", "1":
		return false
	default:
		return true
	}
}

func readFilePrefix(path string, maxBytes int64) (string, error) {
	f, err := os.Open(path) // #nosec G304 -- path is discovered from trusted skill/command directories
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func clipRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}
