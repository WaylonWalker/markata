package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// runLintInTestSite creates a site with the default config (encryption enabled
// with default_key "default") and runs lint over its files.
func runLintInTestSite(t *testing.T, files map[string]string) (stdout string, err error) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("MARKATA_GO_ENCRYPTION_KEY_DEFAULT", "")
	t.Setenv("MARKATA_GO_ENCRYPTION_KEY_DIARY", "")
	config := "[markata-go]\ntitle = \"Test\"\n\n[markata-go.glob]\npatterns = [\"posts/**/*.md\"]\n\n[markata-go.encryption]\nprivate_tags = { diary = \"diary\" }\n"
	if writeErr := os.WriteFile("markata-go.toml", []byte(config), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	for name, content := range files {
		if mkErr := os.MkdirAll(filepath.Dir(name), 0o755); mkErr != nil {
			t.Fatal(mkErr)
		}
		if writeErr := os.WriteFile(name, []byte(content), 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}

	previousCfg, previousFix, previousDryRun, previousCmd := cfgFile, lintFix, lintDryRun, currentCmd
	t.Cleanup(func() {
		cfgFile, lintFix, lintDryRun, currentCmd = previousCfg, previousFix, previousDryRun, previousCmd
	})
	cfgFile, lintFix, lintDryRun = "", false, false
	out := bytes.NewBuffer(nil)
	cmd := &cobra.Command{Use: "lint"}
	cmd.SetOut(out)
	cmd.SetErr(bytes.NewBuffer(nil))
	currentCmd = cmd
	err = runLintCommand(cmd, nil)
	return out.String(), err
}

func TestLint_EncryptionKeyRequiredOnlyForPrivatePosts(t *testing.T) {
	public := "---\ntitle: \"Hello\"\ndate: 2026-01-01\npublished: true\n---\n\nHello.\n"
	tests := []struct {
		name      string
		files     map[string]string
		wantError bool
		wantKey   string
	}{
		{
			name:  "fresh site without private posts",
			files: map[string]string{"posts/hello.md": public},
		},
		{
			name:  "explicitly public post with a private tag",
			files: map[string]string{"posts/a.md": "---\ntitle: A\ntags: [diary]\nprivate: false\n---\n\nA\n"},
		},
		{
			name:  "draft private post",
			files: map[string]string{"posts/a.md": "---\ntitle: A\nprivate: true\ndraft: true\n---\n\nA\n"},
		},
		{
			name:      "private post uses the default key",
			files:     map[string]string{"posts/hello.md": public, "posts/hidden.md": "---\ntitle: Hidden\nprivate: true\n---\n\nNot public.\n"},
			wantError: true, wantKey: "MARKATA_GO_ENCRYPTION_KEY_DEFAULT",
		},
		{
			name:      "private tag uses the tag key",
			files:     map[string]string{"posts/day.md": "---\ntitle: Day\ntags: [Diary]\n---\n\nToday.\n"},
			wantError: true, wantKey: "MARKATA_GO_ENCRYPTION_KEY_DIARY",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, err := runLintInTestSite(t, tt.files)
			if (err != nil) != tt.wantError {
				t.Fatalf("lint error = %v, want error %v; output:\n%s", err, tt.wantError, stdout)
			}
			hasKeyIssue := strings.Contains(stdout, "[encryption-config]")
			if hasKeyIssue != tt.wantError {
				t.Fatalf("encryption issue reported = %v, want %v; output:\n%s", hasKeyIssue, tt.wantError, stdout)
			}
			if tt.wantKey != "" && !strings.Contains(stdout, tt.wantKey) {
				t.Fatalf("output does not name %s:\n%s", tt.wantKey, stdout)
			}
		})
	}
}

func TestLint_FixTipUsesInvokedBinaryName(t *testing.T) {
	previousName := activeCLIName
	t.Cleanup(func() { activeCLIName = previousName })
	for _, name := range []string{"markata", "markata-go"} {
		activeCLIName = name
		stdout, err := runLintInTestSite(t, map[string]string{
			"posts/a.md": "---\ntitle: A\ndate: 2026-01-01\n---\n\n![](image.png)\n",
		})
		if err != nil {
			t.Fatalf("lint with only warnings returned %v", err)
		}
		want := "Run '" + name + " lint --fix'"
		if !strings.Contains(stdout, want) {
			t.Fatalf("tip for %s missing %q:\n%s", name, want, stdout)
		}
	}
}
