package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

func TestExport_KubernetesLabs(t *testing.T) {
	output := t.TempDir()
	if err := export(output); err != nil {
		t.Fatal(err)
	}
	appearance, err := plugins.BuildStandaloneAppearance()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"article.css", "article.mjs", "engine.mjs", "LICENSES.txt"} {
		id := "assets/kubernetes-lab/" + name
		data, err := os.ReadFile(filepath.Join(output, "appearance", filepath.FromSlash(id)))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) == 0 || !bytes.Equal(data, appearance.Assets[id]) {
			t.Fatalf("export changed %s", id)
		}
	}
}
