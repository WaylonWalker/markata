package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

func TestRenderCommand_JSON(t *testing.T) {
	cmd := newRenderCommand()
	cmd.SetIn(strings.NewReader("# Test\n"))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--json", "--inline-assets"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}

	var result plugins.StandaloneResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != 1 || !strings.Contains(result.HTML, "Test") || !strings.Contains(result.HeadHTML, "<style>") {
		t.Fatal("incomplete result")
	}
}

func TestRenderCommand_KubernetesLabs(t *testing.T) {
	source := "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n\n```k8s-view\ncluster: demo\n```\n"
	for _, mode := range []string{"off", "static", "interactive", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			cmd := newRenderCommand()
			cmd.SetIn(strings.NewReader(source))
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetArgs([]string{"--json", "--kubernetes-labs", mode, "--asset-base", "/labs"})
			err := cmd.Execute()
			if mode == "invalid" {
				if err == nil || !strings.Contains(err.Error(), "unsupported standalone Kubernetes labs mode") {
					t.Fatalf("expected mode error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var result plugins.StandaloneResult
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Features["kubernetes_labs"] != (mode != "off") || result.Features["kubernetes_labs_error"] {
				t.Fatalf("unexpected features: %v", result.Features)
			}
			if strings.Contains(result.BodyEndHTML, "/labs/assets/kubernetes-lab/article.mjs") != (mode == "interactive") {
				t.Fatalf("incorrect lab assets: %s", result.BodyEndHTML)
			}
		})
	}
}
func TestRenderCommand_Capabilities(t *testing.T) {
	cmd := newRenderCommand()
	cmd.SetIn(strings.NewReader("this is not rendered"))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--capabilities"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var capabilities plugins.StandaloneCapabilities
	if err := json.Unmarshal(out.Bytes(), &capabilities); err != nil {
		t.Fatal(err)
	}
	if capabilities.SchemaVersion != plugins.StandaloneSchemaVersion ||
		capabilities.Renderer != "markata-standalone" || capabilities.LoadsSiteConfig ||
		capabilities.ExternalURLAudit {
		t.Fatalf("unexpected capabilities: %+v", capabilities)
	}
	if strings.Contains(out.String(), "this is not rendered") {
		t.Fatal("capability discovery should not read or render stdin")
	}
}

func TestRenderCommand_CapabilitiesConflict(t *testing.T) {
	for _, flags := range [][]string{
		{"--capabilities", "--appearance"},
		{"--capabilities", "--workspace", "some-site"},
	} {
		cmd := newRenderCommand()
		cmd.SetArgs(flags)
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Fatalf("flags %v: expected conflicting mode error, got %v", flags, err)
		}
	}
}

func TestRenderCommand_Stdio(t *testing.T) {
	cmd := newRenderCommand()
	cmd.SetIn(strings.NewReader("{\"id\":\"a\",\"op\":\"capabilities\"}\n{\"id\":\"b\",\"op\":\"render\",\"source\":\"# OK\"}\n"))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--stdio"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two JSONL responses: %s", out.String())
	}
	var caps map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &caps); err != nil {
		t.Fatal(err)
	}
	if caps["ok"] != true || caps["capabilities"] == nil {
		t.Fatalf("missing capabilities: %+v", caps)
	}
	var response map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &response); err != nil {
		t.Fatal(err)
	}
	if response["ok"] != true || response["result"] == nil {
		t.Fatalf("missing render result: %+v", response)
	}
}

func TestRenderCommand_StdioRejectsConflictingOptions(t *testing.T) {
	for _, flags := range [][]string{
		{"--stdio", "--unsafe"},
		{"--stdio", "--inline-assets"},
		{"--stdio", "--kubernetes-labs", "off"},
	} {
		cmd := newRenderCommand()
		cmd.SetArgs(flags)
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "per-request JSON options") {
			t.Fatalf("flags %v: expected stdio option error, got %v", flags, err)
		}
	}
}

func TestRenderCommand_StdioWorkspace(t *testing.T) {
	cmd := newRenderCommand()
	cmd.SetIn(strings.NewReader("{\"id\":\"workspace\",\"op\":\"render\",\"source\":\"# Configured\"}\n"))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--stdio", "--workspace", t.TempDir()})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var response struct {
		OK     bool                      `json:"ok"`
		Result *plugins.StandaloneResult `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.OK || response.Result == nil || !strings.Contains(response.Result.HTML, "Configured") {
		t.Fatalf("workspace stdio render failed: %s", out.String())
	}
}

func TestRenderCommand_SafeAttrsAndVideoHosts(t *testing.T) {
	source := "# Title {onclick=x style=color:red .lead}\n\n![Good](https://videos.example.com/a.mp4)\n\n![Bad](https://evil.example/b.mp4)\n"
	render := func(args ...string) (string, error) {
		cmd := newRenderCommand()
		cmd.SetIn(strings.NewReader(source))
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		err := cmd.Execute()
		return out.String(), err
	}
	html, err := render("--safe-attrs", "--video-hosts", "videos.example.com,.cdn.example.org")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<h1 class="lead"`, `<source src="https://videos.example.com/a.mp4"`, `<a class="md-video-link" href="https://evil.example/b.mp4">Bad</a>`} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "color:red") {
		t.Fatalf("safe attrs kept style:\n%s", html)
	}
	if html, err = render("--video-hosts="); err != nil || strings.Contains(html, "<video") {
		t.Fatalf("empty --video-hosts must allow no host: %v\n%s", err, html)
	}
	if html, err = render(); err != nil || strings.Contains(html, "md-video-link") {
		t.Fatalf("default output changed: %v\n%s", err, html)
	}
	if _, err = render("--safe-attrs", "--unsafe"); err == nil || !strings.Contains(err.Error(), "safe_attrs cannot be combined") {
		t.Fatalf("expected conflict error, got %v", err)
	}
	if _, err = render("--video-hosts", "https://videos.example.com/"); err == nil || !strings.Contains(err.Error(), "invalid video host") {
		t.Fatalf("expected host error, got %v", err)
	}
	html, err = render("--safe-attrs", "--safe-id-prefix", "user-content-", "--safe-data-attrs", "data-step-color")
	if err != nil || !strings.Contains(html, `<h1 class="lead" id="user-content-title">`) {
		t.Fatalf("--safe-id-prefix not applied: %v\n%s", err, html)
	}
	if _, err = render("--safe-id-prefix", "user-content-"); err == nil || !strings.Contains(err.Error(), "needs safe_attrs") {
		t.Fatalf("expected prefix error, got %v", err)
	}
	if _, err = render("--safe-data-attrs", "data-markata-x"); err == nil || !strings.Contains(err.Error(), "invalid safe data attribute") {
		t.Fatalf("expected data attribute error, got %v", err)
	}
	for _, flag := range []string{"--safe-attrs", "--video-hosts=videos.example.com", "--safe-data-attrs=data-x", "--safe-id-prefix=u-"} {
		cmd := newRenderCommand()
		cmd.SetIn(strings.NewReader(""))
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{"--stdio", flag})
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "per-request JSON options") {
			t.Fatalf("--stdio with %s: expected conflict, got %v", flag, err)
		}
	}
}
