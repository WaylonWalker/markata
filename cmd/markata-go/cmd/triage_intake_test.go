package cmd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func resetTriageIntakeFlags(t *testing.T) {
	t.Helper()
	beforeCategory, beforeScope, beforePost := triageCategory, triageScope, triagePost
	beforeAction, beforeFeature, beforeGoal := triageAction, triageFeature, triageGoal
	beforeIssue, beforeTo, beforeAgent, beforeNoInput := triageIssue, triageTo, triageAgent, noInput
	t.Cleanup(func() {
		triageCategory, triageScope, triagePost = beforeCategory, beforeScope, beforePost
		triageAction, triageFeature, triageGoal = beforeAction, beforeFeature, beforeGoal
		triageIssue, triageTo, triageAgent, noInput = beforeIssue, beforeTo, beforeAgent, beforeNoInput
	})
	triageCategory, triageScope, triagePost = "", "", ""
	triageAction, triageFeature, triageGoal = "", "", ""
	triageIssue, triageTo, triageAgent, noInput = "", triageStdout, "", true
}

func TestTriageIntakeInteractiveQuestionsInFixedOrder(t *testing.T) {
	resetTriageIntakeFlags(t)
	beforeSiteDir := siteDir
	t.Cleanup(func() { siteDir = beforeSiteDir })
	siteDir = t.TempDir()
	post := filepath.Join(siteDir, "posts", "story.md")
	if err := os.MkdirAll(filepath.Dir(post), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(post, []byte("# Story"), 0o600); err != nil {
		t.Fatal(err)
	}
	var errOutput bytes.Buffer
	cmd := &cobra.Command{Use: "triage"}
	cmd.SetIn(strings.NewReader("turn existing history into a visual timeline\n"))
	cmd.SetErr(&errOutput)
	expected := []string{"category", "post", "action", "feature"}
	values := map[string]string{
		"category": "post", "post": "posts/story.md",
		"action": "enhance", "feature": "road",
	}
	i := 0
	picker := func(q triageQuestion, options []string) (string, error) {
		if i >= len(expected) || q.key != expected[i] {
			t.Fatalf("picker order: got %s at position %d, wanted %v", q.key, i, expected)
		}
		i++
		for _, option := range options {
			if option == values[q.key] {
				return option, nil
			}
		}
		t.Fatalf("expected fuzzy option %q for %s, got %v", values[q.key], q.key, options)
		return "", nil
	}
	req, issue, err := resolveTriageIntakeWithPicker(cmd, true, picker)
	if err != nil {
		t.Fatalf("intake failed: %v", err)
	}
	if i != len(expected) || issue != "" || req.Category != "post" || req.Post != "posts/story.md" || req.Action != "enhance" || req.Feature != "road" || req.Goal != "turn existing history into a visual timeline" {
		t.Fatalf("unexpected intake: %#v; issue=%q; picks=%d", req, issue, i)
	}
	if len(req.Missing) != 0 {
		t.Fatalf("interactive intake left missing questions: %v", req.Missing)
	}
	questions := []string{
		"What kind of help do you need?",
		"Which Markdown post should I work on",
		"What do you want to do with this post?",
		"Which post feature is involved?",
		"What do you want to add or change?",
	}
	prev := -1
	for _, question := range questions {
		at := strings.Index(errOutput.String(), question)
		if at <= prev {
			t.Fatalf("questions out of order or absent: %s\n%s", question, errOutput.String())
		}
		prev = at
	}
}

func TestTriageIntakeSkipsSuppliedFlags(t *testing.T) {
	resetTriageIntakeFlags(t)
	triagePost = "posts/chart.md"
	triageAction = "debug"
	triageFeature = "chart"
	triageIssue = "Chart doesn't appear in the output"
	var errOutput bytes.Buffer
	cmd := &cobra.Command{Use: "post"}
	cmd.SetIn(strings.NewReader(""))
	cmd.SetErr(&errOutput)
	req, issue, err := resolveTriageIntake(cmd, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(req.Missing) != 0 || errOutput.Len() != 0 || req.Category != "post" || issue != triageIssue {
		t.Fatalf("should be fully specified: %#v, issue=%q, stderr=%q", req, issue, errOutput.String())
	}
	prompt := buildTriageIntakePrompt(triageFacts{Version: "v0.14.0"}, issue, req)
	for _, want := range []string{"- Action: debug", "- Feature: chart", "posts/chart.md", "Chart doesn't appear", "Do not repeat answered questions"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("missing %q in prompt", want)
		}
	}
}

func TestTriageIntakeNoninteractiveIsPromptOnly(t *testing.T) {
	resetTriageIntakeFlags(t)
	var stdout, stderr bytes.Buffer
	cmd := &cobra.Command{Use: "post"}
	cmd.SetIn(strings.NewReader("SHOULD NOT BE CONSUMED\n"))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := runTriageCommand(cmd, nil); err != nil {
		t.Fatal(err)
	}
	prompt := stdout.String()
	if stderr.Len() != 0 || !strings.HasPrefix(prompt, "# Markata troubleshooting handoff\n") {
		t.Fatalf("prompt-only contract failed: stdout=%q, stderr=%q", prompt, stderr.String())
	}
	if !strings.Contains(prompt, "Unanswered intake questions") || !strings.Contains(prompt, "Which Markdown post should I work on") ||
		!strings.Contains(prompt, "What do you want to do with this post?") || strings.Contains(prompt, "SHOULD NOT BE CONSUMED") {
		t.Fatalf("unanswered deterministic questions missing: %q", prompt)
	}
}

func TestTriageIntakeLintScopeAndConflicts(t *testing.T) {
	resetTriageIntakeFlags(t)
	triagePost = "posts/example.md"
	cmd := &cobra.Command{Use: "lint"}
	req, _, err := resolveTriageIntake(cmd, false)
	if err != nil || req.Category != "lint" || req.Scope != "post" || req.Post != "posts/example.md" || len(req.Missing) != 0 {
		t.Fatalf("lint post inference failed: %#v, %v", req, err)
	}
	triageScope = "site"
	if _, _, err := resolveTriageIntake(cmd, false); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("expected conflicting lint scope to fail: %v", err)
	}
	triagePost, triageScope, triageAction = "", "", "enhance"
	if _, _, err := resolveTriageIntake(cmd, false); err == nil || !strings.Contains(err.Error(), "not lint") {
		t.Fatalf("expected action to be rejected for lint: %v", err)
	}
}

func TestTriageIntakeValidatesFlagsAndAnswers(t *testing.T) {
	resetTriageIntakeFlags(t)
	cmd := &cobra.Command{Use: "post"}
	triagePost, triageAction, triageFeature = "posts/x.md", "wrong", "road"
	if _, _, err := resolveTriageIntake(cmd, false); err == nil || !strings.Contains(err.Error(), "invalid --action") {
		t.Fatalf("invalid action accepted: %v", err)
	}
	triageAction, triageFeature, triageGoal = "enhance", "road", strings.Repeat("x", 4001)
	if _, _, err := resolveTriageIntake(cmd, false); err == nil || !strings.Contains(err.Error(), "4000") {
		t.Fatalf("oversized goal accepted: %v", err)
	}
	triageGoal = "visualize release history"
	triageFeature = "roads"
	if _, _, err := resolveTriageIntake(cmd, false); err == nil || !strings.Contains(err.Error(), "invalid --feature") {
		t.Fatalf("unsupported feature accepted: %v", err)
	}
}

func TestTriageSubcommandsInheritFlagsAndBypassBrokenSite(t *testing.T) {
	for _, name := range []string{"lint", "post"} {
		child, _, err := triageCmd.Find([]string{name})
		if err != nil || child == triageCmd {
			t.Fatalf("missing triage %s subcommand: %v", name, err)
		}
		if !isTriageCommand(child) {
			t.Fatalf("root pre-run would reject a broken site directory for %s", name)
		}
		// Read the declared flag sets directly: InheritedFlags would merge
		// persistent flags into the shared command tree as a side effect.
		for _, flag := range []string{"to", "issue", "post", "category", "scope", "action", "feature", "goal"} {
			declared := triageCmd.PersistentFlags().Lookup(flag)
			if declared == nil {
				t.Fatalf("triage does not declare persistent --%s", flag)
			}
			if own := child.Flags().Lookup(flag); own != nil && own != declared {
				t.Fatalf("%s shadows the inherited --%s", name, flag)
			}
			if child.PersistentFlags().Lookup(flag) != nil {
				t.Fatalf("%s redeclares --%s", name, flag)
			}
		}
	}

	// Run the real CLI with a missing site directory: each subcommand must
	// still produce a handoff instead of failing in the root pre-run.
	for _, name := range []string{"lint", "post"} {
		t.Run(name+" with missing site", func(t *testing.T) {
			missing := filepath.Join(t.TempDir(), "missing")
			// #nosec G204 G702 -- Executes this Go test binary with a fixed test name, not user input.
			proc := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTriageCLISubprocess$")
			proc.Env = append(os.Environ(),
				"MARKATA_TRIAGE_CLI_TEST=1",
				"MARKATA_TRIAGE_MISSING_SITE="+missing,
				"MARKATA_TRIAGE_SUBCOMMAND="+name,
			)
			var stderr bytes.Buffer
			proc.Stderr = &stderr
			out, err := proc.Output()
			if err != nil {
				t.Fatalf("triage %s with a missing site failed: %v\nstderr: %s", name, err, stderr.String())
			}
			if !strings.Contains(string(out), "requested site directory missing or inaccessible") ||
				!strings.Contains(string(out), "- Category: "+name) {
				t.Fatalf("triage %s handoff is incomplete: %q", name, out)
			}
		})
	}
}

// TestTriageGenericIssueIsOptional keeps generic interactive triage
// compatible: an empty issue is recorded as unanswered, not an error.
func TestTriageGenericIssueIsOptional(t *testing.T) {
	resetTriageIntakeFlags(t)
	triageCategory = triageCategoryGeneral
	cmd := &cobra.Command{Use: "triage"}
	cmd.SetIn(strings.NewReader("\n"))
	cmd.SetErr(io.Discard)
	request, issue, err := resolveTriageIntakeWithPicker(cmd, true, func(q triageQuestion, _ []string) (string, error) {
		t.Fatalf("no picker expected for %s", q.key)
		return "", nil
	})
	if err != nil || issue != "" {
		t.Fatalf("an empty generic issue must be accepted: issue=%q err=%v", issue, err)
	}
	if len(request.Missing) != 1 || request.Missing[0] != triageQuestions[triageKeyIssue].prompt {
		t.Fatalf("an empty issue should be recorded as unanswered: %#v", request.Missing)
	}
}

// TestTriageEOFCancelsIntake treats Ctrl-D like Escape: intake stops and
// the command exits successfully without a handoff.
func TestTriageEOFCancelsIntake(t *testing.T) {
	resetTriageIntakeFlags(t)
	triageCategory = triageCategoryGeneral
	cmd := &cobra.Command{Use: "triage"}
	cmd.SetIn(strings.NewReader(""))
	cmd.SetErr(io.Discard)
	_, _, err := resolveTriageIntakeWithPicker(cmd, true, triageFuzzyPick)
	if !errors.Is(err, errTriageIntakeCanceled) {
		t.Fatalf("EOF should cancel intake like Escape: %v", err)
	}
}

func TestTriagePostPathMustStayInsideSite(t *testing.T) {
	for _, path := range []string{"/etc/passwd.md", "../outside.md", "posts/../../outside.md", `..\outside.md`} {
		t.Run("flag "+path, func(t *testing.T) {
			resetTriageIntakeFlags(t)
			triagePost = path
			triageAction = triageActionReview
			cmd := &cobra.Command{Use: "post"}
			if _, _, err := resolveTriageIntake(cmd, false); err == nil || !strings.Contains(err.Error(), "relative to the site") {
				t.Fatalf("--post %q must be rejected: %v", path, err)
			}
		})
		t.Run("typed "+path, func(t *testing.T) {
			resetTriageIntakeFlags(t)
			triageAction = triageActionReview
			cmd := &cobra.Command{Use: "post"}
			cmd.SetIn(strings.NewReader(path + "\n"))
			cmd.SetErr(io.Discard)
			beforeSiteDir := siteDir
			t.Cleanup(func() { siteDir = beforeSiteDir })
			siteDir = t.TempDir() // No posts: the path is typed, not picked.
			_, _, err := resolveTriageIntakeWithPicker(cmd, true, func(q triageQuestion, _ []string) (string, error) {
				t.Fatalf("no picker expected for %s", q.key)
				return "", nil
			})
			if err == nil || !strings.Contains(err.Error(), "relative to the site") {
				t.Fatalf("typed path %q must be rejected: %v", path, err)
			}
		})
	}
	resetTriageIntakeFlags(t)
	triagePost = "posts/ok..md"
	triageAction = triageActionReview
	if _, _, err := resolveTriageIntake(&cobra.Command{Use: "post"}, false); err != nil {
		t.Fatalf("a relative path with dots in a name is valid: %v", err)
	}
}
