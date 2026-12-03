//go:build drawio_experimental && !js

package plugins

import (
	"os"
	"strings"
	"testing"
)

func TestDrawioExperimentalStandalone(t *testing.T) {
	source, err := os.ReadFile("../../tools/drawio-renderer-spike/flow.drawio")
	if err != nil {
		t.Fatal(err)
	}
	markdown := "Before\n\n" + "```drawio\n" + string(source) + "```\n\nAfter"
	result, err := RenderStandalone(markdown, StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Features[drawioName] || !strings.Contains(result.HTML, "data:image/svg+xml;base64,") || !strings.Contains(result.HTML, "Before") || !strings.Contains(result.HTML, "After") {
		t.Fatalf("missing rendered diagram or surrounding text: %s", result.HTML)
	}
	if _, err := RenderStandalone("```drawio\nnot XML\n```", StandaloneOptions{}); err == nil {
		t.Fatal("malformed diagram must fail")
	}
	if _, ok := PluginByName(drawioName); !ok {
		t.Fatal("experimental site plugin not registered")
	}
}
