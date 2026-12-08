package session

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	commandFileMaxBytes  = 20000
	commandDescMaxChars  = 200
	argumentsPlaceholder = "$ARGUMENTS"
)

// CommandKind classifies where a slash command comes from.
type CommandKind string

const (
	// CommandBuiltin is a built-in prompt command shipped with noharness (/init, /review).
	CommandBuiltin CommandKind = "builtin"
	// CommandSkill is a slash command generated from a discovered SKILL.md.
	CommandSkill CommandKind = "skill"
	// CommandFile is a user- or project-defined Markdown file in commands/*.md.
	CommandFile CommandKind = "file"
)

// Command describes a slash command that expands into a user message.
type Command struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Kind        CommandKind `json:"kind"`
	Path        string      `json:"path,omitempty"`
}

type builtinCommand struct {
	description string
	body        string
}

var (
	validCommandName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	builtinCommands  = map[string]builtinCommand{
		"init": {
			description: "write an AGENTS.md for this repository",
			body: "Look through this repository and write an AGENTS.md at its root for coding agents that work here: " +
				"how to set it up, build, lint and run the tests (the exact commands), how the code is laid out, and " +
				"the conventions and rules that matter here. Keep it short and specific to this repository. If there " +
				"is an AGENTS.md already, improve it rather than starting over.\n\n$ARGUMENTS",
		},
		"review": {
			description: "review the uncommitted changes",
			body: "Review my uncommitted changes (`git diff` and `git diff --staged`, and new files) as a careful " +
				"reviewer would: bugs, missed cases, and anything that does not do what it seems to mean, most " +
				"important first, each with the file and line. Do not change any file.\n\n$ARGUMENTS",
		},
	}
)

// CommandDirs returns the ordered list of directories searched for `*.md` slash commands.
func CommandDirs(homeDir, workdir string, includeProject bool) []string {
	var dirs []string
	if strings.TrimSpace(homeDir) != "" {
		dirs = append(dirs, filepath.Join(homeDir, "commands"))
	}
	if !includeProject || strings.TrimSpace(workdir) == "" {
		return dirs
	}
	for _, base := range projectRoots(workdir) {
		dirs = append(dirs,
			filepath.Join(base, ".noharness", "commands"),
			filepath.Join(base, ".freehand", "commands"),
		)
	}
	return dirs
}

// AvailableCommands returns all message-expanding slash commands (built-ins,
// skills, and Markdown command files), sorted by name. Names listed in reserved
// are omitted so host UI commands keep their meaning.
func AvailableCommands(homeDir, workdir string, includeProject bool, reserved []string) []Command {
	found := make(map[string]Command, len(builtinCommands))
	for name, b := range builtinCommands {
		found[name] = Command{
			Name:        name,
			Description: b.description,
			Kind:        CommandBuiltin,
		}
	}
	for _, s := range DiscoverSkills(homeDir, workdir, includeProject) {
		name := strings.ToLower(s.Name)
		if !validCommandName.MatchString(name) {
			continue
		}
		desc := clipRunes(s.Description, commandDescMaxChars)
		if desc == "" {
			desc = "a skill"
		}
		found[name] = Command{
			Name:        name,
			Description: desc,
			Kind:        CommandSkill,
			Path:        s.Path,
		}
	}
	for _, root := range CommandDirs(homeDir, workdir, includeProject) {
		scanCommandDir(root, found)
	}

	skip := make(map[string]struct{}, len(reserved))
	for _, r := range reserved {
		skip[strings.TrimPrefix(r, "/")] = struct{}{}
	}

	out := make([]Command, 0, len(found))
	for _, cmd := range found {
		if _, blocked := skip[cmd.Name]; blocked {
			continue
		}
		out = append(out, cmd)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// ExpandCommand expands a leading `/name args` slash command into the full
// message text sent to the model. It returns ("", false) when input does not
// match any available command.
func ExpandCommand(homeDir, workdir, input string, includeProject bool, reserved []string) (string, bool) {
	trimmed := strings.TrimSpace(input)
	if !strings.HasPrefix(trimmed, "/") {
		return "", false
	}
	head, rest, _ := strings.Cut(trimmed, " ")
	name := strings.ToLower(strings.TrimPrefix(head, "/"))
	args := strings.TrimSpace(rest)

	var match *Command
	for _, c := range AvailableCommands(homeDir, workdir, includeProject, reserved) {
		if c.Name == name {
			cmdCopy := c
			match = &cmdCopy
			break
		}
	}
	if match == nil {
		return "", false
	}

	body, ok := loadCommandBody(*match)
	if !ok {
		return "", false
	}
	if strings.Contains(body, argumentsPlaceholder) {
		body = strings.ReplaceAll(body, argumentsPlaceholder, args)
	} else if args != "" {
		body = strings.TrimRight(body, " \t\r\n") + "\n\n" + args
	}
	return strings.TrimSpace(body), true
}

func scanCommandDir(root string, found map[string]Command) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		stem := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		name := strings.ToLower(stem)
		if !validCommandName.MatchString(name) {
			continue
		}
		path := filepath.Join(root, entry.Name())
		head, err := readFilePrefix(path, commandFileMaxBytes)
		if err != nil {
			continue
		}
		desc := ParseFrontMatter(head)["description"]
		if desc == "" {
			desc = firstContentLine(head)
		}
		found[name] = Command{
			Name:        name,
			Description: clipRunes(collapseWhitespace(desc), commandDescMaxChars),
			Kind:        CommandFile,
			Path:        path,
		}
	}
}

func loadCommandBody(cmd Command) (string, bool) {
	switch cmd.Kind {
	case CommandBuiltin:
		b, ok := builtinCommands[cmd.Name]
		return b.body, ok
	case CommandSkill:
		return fmt.Sprintf("Use the `%s` skill: read %s first and follow it.\n\n%s",
			cmd.Name, cmd.Path, argumentsPlaceholder), true
	case CommandFile:
		raw, err := os.ReadFile(cmd.Path) // #nosec G304 -- path discovered from trusted command dirs
		if err != nil {
			return "", false
		}
		return stripFrontMatter(string(raw)), true
	default:
		return "", false
	}
}

func stripFrontMatter(text string) string {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return text
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return text
}

func firstContentLine(text string) string {
	for _, line := range strings.Split(stripFrontMatter(text), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
		}
	}
	return ""
}
