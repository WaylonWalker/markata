package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

func TestRenderCommand_IDPrefix(t *testing.T) {
	source := "## Setup\n\nSee [setup](#setup).\n\n```chartjs\n" +
		`{"type":"bar","data":{"labels":["a"],"datasets":[{"label":"x","data":[1]}]}}` + "\n```\n"
	cmd := newRenderCommand()
	cmd.SetIn(strings.NewReader(source))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--json", "--id-prefix", "note-42-"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var result plugins.StandaloneResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.HTML, `id="note-42-setup"`) || !strings.Contains(result.HTML, `href="#note-42-setup"`) ||
		!strings.Contains(result.HTML, `<canvas id="note-42-chartjs-`) {
		t.Fatalf("ids are not prefixed:\n%s", result.HTML)
	}
	script := ""
	for _, asset := range result.Assets {
		script += asset.Content
	}
	if !strings.Contains(script, "document.getElementById('note-42-chartjs-") {
		t.Fatal("the chart init script must look up the prefixed canvas id")
	}

	for _, prefix := range []string{"42-note", "note 42", "-x"} {
		cmd := newRenderCommand()
		cmd.SetIn(strings.NewReader(source))
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{"--id-prefix", prefix})
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "id prefix must start with an ASCII letter") {
			t.Fatalf("prefix %q: expected a validation error, got %v", prefix, err)
		}
	}

	stdio := newRenderCommand()
	stdio.SetArgs([]string{"--stdio", "--id-prefix", "a-"})
	if err := stdio.Execute(); err == nil || !strings.Contains(err.Error(), "per-request JSON options") {
		t.Fatalf("--stdio must take id_prefix per request, got %v", err)
	}
}
