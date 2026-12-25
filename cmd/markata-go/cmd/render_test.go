package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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

func TestRenderCommand_AssetsOnly(t *testing.T) {
	cmd := newRenderCommand()
	cmd.SetIn(strings.NewReader("stdin must not be read"))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--assets-only", "--features", "chartjs,mermaid", "--mermaid-mode", "client", "--inline-assets"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var result plugins.StandaloneResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	want, err := plugins.StandaloneAssets([]string{"chartjs", "mermaid"},
		plugins.StandaloneOptions{MermaidMode: "client", InlineAssets: true, AssetBase: "/markata-assets", KubernetesLabs: "off"})
	if err != nil {
		t.Fatal(err)
	}
	if result.HTML != "" || len(result.Assets) != len(want.Assets) || result.BodyEndHTML != want.BodyEndHTML ||
		!result.Features["chartjs"] || !result.Features["mermaid"] || result.Features["code"] {
		t.Fatalf("unexpected assets-only result: %s", out.String())
	}
}

func TestRenderCommand_AssetsOnlyErrors(t *testing.T) {
	for _, tt := range []struct {
		flags []string
		want  string
	}{
		{[]string{"--assets-only", "--features", "chartjs,sparkles"}, "valid features: 3mf_model, admonitions, anchors, chartjs"},
		{[]string{"--features", "chartjs"}, "--features requires --assets-only"},
		{[]string{"--assets-only", "--capabilities"}, "cannot be combined"},
		{[]string{"--assets-only", "--features", "chartjs", "--chart-table", "bogus"}, "chart table"},
		{[]string{"--stdio", "--assets-only"}, "per-request JSON options"},
		{[]string{"--stdio", "--chart-table", "open"}, "per-request JSON options"},
	} {
		cmd := newRenderCommand()
		cmd.SetIn(strings.NewReader(""))
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs(tt.flags)
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("flags %v: expected %q, got %v", tt.flags, tt.want, err)
		}
	}
}

func TestRenderCommand_ChartTable(t *testing.T) {
	chart := "```chartjs\n{\"type\":\"bar\",\"data\":{\"labels\":[\"A\"],\"datasets\":[{\"data\":[1]}]}}\n```\n"
	configured := t.TempDir()
	if err := os.WriteFile(filepath.Join(configured, "markata-go.toml"),
		[]byte("[markata-go.chartjs]\ndata_display = \"open\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name  string
		flags []string
		open  bool
	}{
		{"default", nil, true},
		{"auto", []string{"--chart-table", "auto"}, true},
		{"open", []string{"--chart-table", "open"}, true},
		{"closed", []string{"--chart-table", "closed"}, false},
		{"workspace_auto", []string{"--workspace", configured}, true},
		{"workspace_closed", []string{"--workspace", configured, "--chart-table", "closed"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newRenderCommand()
			cmd.SetIn(strings.NewReader(chart))
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetArgs(tt.flags)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out.String(), `<details class="chartjs-data" open>`); got != tt.open {
				t.Fatalf("open = %v, want %v: %s", got, tt.open, out.String())
			}
			if !strings.Contains(out.String(), `<details class="chartjs-data"`) {
				t.Fatalf("missing chart data fallback: %s", out.String())
			}
		})
	}
	cmd := newRenderCommand()
	cmd.SetIn(strings.NewReader(chart))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"--chart-table", "sideways"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "chart table") {
		t.Fatalf("expected chart table error, got %v", err)
	}
}

// TestRenderCommand_AssetsOnlyVendorLibraries pins the argv that
// markata.assets(["chartjs","mermaid"], inline=True, mermaid_mode="client")
// sends. Reports self-hosts Mermaid and Chart.js from this call, so the
// complete vendored files must come back, in plain and packed-asset builds.
func TestRenderCommand_AssetsOnlyVendorLibraries(t *testing.T) {
	libraries := []struct {
		id, marker string
		minBytes   int
	}{
		// UMD bundle that assigns the global `mermaid` (about 3.3 MB).
		{"assets/vendor/mermaid/mermaid.min.js", ".mermaid=", 1 << 20},
		// UMD bundle with the Chart.js license banner (about 205 KB).
		{"assets/vendor/chartjs/chart.min.js", "Chart.js v", 100 << 10},
	}
	for _, inline := range []bool{true, false} {
		args := []string{"--json", "--asset-base", "/markata-assets"}
		if inline {
			args = append(args, "--inline-assets")
		}
		args = append(args, "--assets-only", "--mermaid-mode", "client", "--kubernetes-labs", "off", "--features", "chartjs,mermaid")
		cmd := newRenderCommand()
		cmd.SetIn(strings.NewReader(""))
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var result plugins.StandaloneResult
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		for _, library := range libraries {
			// Compare with the checked-in file, not the embedded copy, so a
			// truncated or missing packed archive cannot pass.
			vendored, err := os.ReadFile(filepath.Join("..", "..", "..", "pkg", "themes", "default", "static", filepath.FromSlash(library.id)))
			if err != nil {
				t.Fatal(err)
			}
			var asset *plugins.RenderAsset
			for i := range result.Assets {
				if result.Assets[i].ID == library.id {
					asset = &result.Assets[i]
				}
			}
			if asset == nil {
				t.Fatalf("inline=%v: missing %s in %s", inline, library.id, out.String()[:200])
			}
			if asset.Kind != "script" || asset.Placement != "body_end" || asset.URL != "" ||
				len(asset.Content) < library.minBytes || !strings.Contains(asset.Content, library.marker) ||
				asset.Content != string(vendored) {
				t.Fatalf("inline=%v: %s is not the complete vendored library (%d bytes)", inline, library.id, len(asset.Content))
			}
			linked := `<script src="/markata-assets/` + library.id + `"></script>`
			if inline {
				if strings.Contains(result.BodyEndHTML, linked) || !strings.Contains(result.BodyEndHTML, library.marker) {
					t.Fatalf("inline tags must embed %s", library.id)
				}
			} else if !strings.Contains(result.BodyEndHTML, linked) {
				t.Fatalf("linked tags must reference %s: %s", library.id, result.BodyEndHTML)
			}
		}
	}
}
