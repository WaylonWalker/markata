package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestRunInitCommand_NoInputFails(t *testing.T) {
	originalNoInput := noInput
	defer func() { noInput = originalNoInput }()

	noInput = true
	err := runInitCommand(initCmd, nil)
	if err == nil {
		t.Fatal("expected error when --no-input is set")
	}
	if err.Error() == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestPlainInitWizard_FirstPostUsesPostTitle(t *testing.T) {
	t.Chdir(t.TempDir())
	previousCmd, previousName := currentCmd, activeCLIName
	t.Cleanup(func() { currentCmd, activeCLIName = previousCmd, previousName })

	var stdout, stderr strings.Builder
	command := &cobra.Command{}
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	// Site title, then defaults for description, author, URL, features, vend
	// and "create first post", then the post title.
	command.SetIn(strings.NewReader("Site Name\n\n\n\n\n\n\nLaunch Notes\n"))
	currentCmd, activeCLIName = command, canonicalCLIName

	if err := runPlainNewProjectWizard(); err != nil {
		t.Fatalf("init wizard: %v", err)
	}

	post, err := os.ReadFile(filepath.Join("posts", "launch-notes.md"))
	if err != nil {
		t.Fatalf("first post not written: %v", err)
	}
	if !strings.Contains(string(post), `title: "Launch Notes"`) || strings.Contains(string(post), "Site Name") {
		t.Fatalf("first post does not carry the post title:\n%s", post)
	}
	if !strings.Contains(string(post), "published: true") {
		t.Fatalf("first post is not published:\n%s", post)
	}
	if want := "Done! Run 'markata serve' to start."; !strings.Contains(stdout.String(), want) {
		t.Fatalf("final hint missing %q:\n%s", want, stdout.String())
	}
}

func TestInitDoneHint_UsesInvokedBinaryName(t *testing.T) {
	previousName := activeCLIName
	t.Cleanup(func() { activeCLIName = previousName })
	for _, name := range []string{"markata", "markata-go"} {
		activeCLIName = name
		if want := "Run '" + name + " serve'"; !strings.Contains(initDoneHint(), want) {
			t.Fatalf("initDoneHint() = %q, want it to contain %q", initDoneHint(), want)
		}
	}
}

func TestNewHelp_ExamplesMatchStarterPlacement(t *testing.T) {
	templates := builtinTemplates()
	examples := map[string]string{
		"post": filepath.ToSlash(filepath.Join(templates["post"].Directory, generateSlug("My First Post")+".md")),
		"page": filepath.ToSlash(filepath.Join(templates["page"].Directory, generateSlug("About")+".md")),
		"docs": filepath.ToSlash(filepath.Join(templates["docs"].Directory, generateSlug("Getting Started")+".md")),
	}
	for name, path := range examples {
		if !strings.Contains(newCmd.Long, "# Create "+path) {
			t.Errorf("new --help does not show the %s template writing %s", name, path)
		}
	}
	if strings.Contains(newCmd.Long, "Slug generated") {
		t.Error("new --help still claims a slug field is generated")
	}
}

func TestCreateFirstPost_NonASCIITitleGetsSafeSlug(t *testing.T) {
	t.Chdir(t.TempDir())
	previousCmd := currentCmd
	t.Cleanup(func() { currentCmd = previousCmd })
	var stdout strings.Builder
	command := &cobra.Command{}
	command.SetOut(&stdout)
	currentCmd = command

	if err := createFirstPost("日本語", false); err != nil {
		t.Fatalf("createFirstPost: %v", err)
	}
	post, err := os.ReadFile(filepath.Join("posts", "first-post.md"))
	if err != nil {
		t.Fatalf("expected posts/first-post.md: %v", err)
	}
	if !strings.Contains(string(post), `title: "日本語"`) {
		t.Fatalf("first post lost its title:\n%s", post)
	}
	if _, err := os.Stat(filepath.Join("posts", ".md")); err == nil {
		t.Fatal("createFirstPost wrote posts/.md")
	}
}
