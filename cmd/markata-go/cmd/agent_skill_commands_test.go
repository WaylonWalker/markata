package cmd

import (
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/agentskill"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// cliMention finds an invocation of either executable name inside code.
// The name must start a command (line start, after a shell separator, or
// after a prompt) so paths such as ./cmd/markata-go and names such as
// markata-go.toml or markata-go-site are not treated as commands.
var cliMention = regexp.MustCompile(`(?:^|[\s$(|&;])(markata(?:-go)?)[ \t]+([^\n|;&#)` + "`" + `]*)`)

var (
	inlineCodeSpan = regexp.MustCompile("`([^`]+)`")
	commandWord    = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// skillCodeSegments returns fenced code lines and inline code spans, the
// places where the skill shows commands for an agent to run.
func skillCodeSegments(src string) []string {
	var segments []string
	var prose strings.Builder
	fence := ""
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		marker := ""
		for _, ch := range []string{"`", "~"} {
			if n := len(trimmed) - len(strings.TrimLeft(trimmed, ch)); n >= 3 {
				marker = strings.Repeat(ch, n)
			}
		}
		switch {
		case fence == "" && marker != "":
			fence = marker
		case fence != "" && strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "":
			fence = ""
		case fence != "":
			segments = append(segments, line)
		default:
			prose.WriteString(line)
			prose.WriteByte(' ')
		}
	}
	for _, match := range inlineCodeSpan.FindAllStringSubmatch(prose.String(), -1) {
		segments = append(segments, match[1])
	}
	return segments
}

func lookupSkillFlag(command *cobra.Command, token string) *pflag.Flag {
	name := strings.TrimLeft(token, "-")
	if i := strings.IndexByte(name, '='); i >= 0 {
		name = name[:i]
	}
	sets := []*pflag.FlagSet{command.Flags(), command.PersistentFlags(), command.InheritedFlags()}
	for _, set := range sets {
		if strings.HasPrefix(token, "--") {
			if flag := set.Lookup(name); flag != nil {
				return flag
			}
			continue
		}
		if len(name) == 1 {
			if flag := set.ShorthandLookup(name); flag != nil {
				return flag
			}
		}
	}
	return nil
}

func findSkillSubcommand(parent *cobra.Command, name string) *cobra.Command {
	for _, child := range parent.Commands() {
		if child.Name() == name || child.HasAlias(name) {
			return child
		}
	}
	return nil
}

// checkSkillInvocation resolves one documented invocation against the
// cobra tree and returns a problem description, or "" when it resolves.
func checkSkillInvocation(args []string) string {
	command := rootCmd
	resolving := true
	for i := 0; i < len(args); i++ {
		token := args[i]
		if token == "--" {
			return ""
		}
		if strings.HasPrefix(token, "-") && len(token) > 1 {
			if token == "--help" || token == "-h" {
				continue
			}
			flag := lookupSkillFlag(command, token)
			if flag == nil {
				return "unknown flag " + token + " for " + command.CommandPath()
			}
			if flag.NoOptDefVal == "" && !strings.Contains(token, "=") {
				i++ // the next token is the flag value
			}
			continue
		}
		if !resolving {
			continue
		}
		if !commandWord.MatchString(token) {
			resolving = false // placeholder, path, quoted value, or Markdown file
			continue
		}
		if token == "help" || token == "completion" {
			return ""
		}
		if child := findSkillSubcommand(command, token); child != nil {
			command = child
			continue
		}
		if command.HasSubCommands() && (command == rootCmd || !command.Runnable()) {
			return "unknown command " + command.CommandPath() + " " + token
		}
		resolving = false
	}
	return ""
}

// TestBundledSkill_CLIReferencesExist keeps the bundled skill honest about
// the CLI: every `markata-go <command> [--flag]` it shows must resolve in
// the cobra command tree of the binary that embeds it.
func TestBundledSkill_CLIReferencesExist(t *testing.T) {
	skillFS, err := agentskill.SiteSkill()
	if err != nil {
		t.Fatal(err)
	}
	files, err := agentskill.ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	problems := map[string][]string{}
	for _, rel := range files {
		if !strings.HasSuffix(rel, ".md") {
			continue
		}
		data, err := fs.ReadFile(skillFS, rel)
		if err != nil {
			t.Fatal(err)
		}
		for _, segment := range skillCodeSegments(string(data)) {
			for _, match := range cliMention.FindAllStringSubmatch(segment, -1) {
				args := strings.Fields(match[2])
				if len(args) == 0 {
					continue
				}
				checked++
				if problem := checkSkillInvocation(args); problem != "" {
					key := rel + ": " + problem
					problems[key] = append(problems[key], strings.TrimSpace(match[0]))
				}
			}
		}
	}
	keys := make([]string, 0, len(problems))
	for key := range problems {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		t.Errorf("%s (in %q)", key, problems[key][0])
	}
	if checked < 50 {
		t.Fatalf("checked only %d CLI mentions; extraction is probably broken", checked)
	}
}

func TestCheckSkillInvocation(t *testing.T) {
	tests := []struct {
		name string
		args string
		ok   bool
	}{
		{"subcommand and flag", "build --fast", true},
		{"alias", "s --port 8001", true},
		{"single file", "serve post.md --fast", true},
		{"positional placeholder", "config get <key>", true},
		{"root flag", "--skill", true},
		{"persistent flag value", "--site-dir ../site list posts", true},
		{"unknown command", "deploy-now", false},
		{"unknown subcommand", "agent reinstall", false},
		{"unknown flag", "build --turbo", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problem := checkSkillInvocation(strings.Fields(tt.args))
			if (problem == "") != tt.ok {
				t.Fatalf("checkSkillInvocation(%q) = %q, want ok=%v", tt.args, problem, tt.ok)
			}
		})
	}
}
