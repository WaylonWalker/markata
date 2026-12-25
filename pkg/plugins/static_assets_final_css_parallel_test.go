package plugins

import (
	"fmt"
	"os"
	"regexp"
	"testing"
)

func TestMayNeedCSSLinkRewrite(t *testing.T) {
	markers := finalCSSMarkers([]finalCSSReplacement{{
		matcher:     regexp.MustCompile(`^css/main\.[0-9a-fA-F]{8}\.css$`),
		destination: "css/main.cafebabe.css",
	}})
	tests := []struct {
		name string
		html string
		want bool
	}{
		{"final name only", `<link rel="stylesheet" href="/css/main.cafebabe.css">`, false},
		{"no stylesheet", `<p>hello</p>`, false},
		{"unhashed name", `<link rel="stylesheet" href="/css/main.css">`, false},
		{"stale name", `<link rel="stylesheet" href="/css/main.deadbeef.css">`, true},
		{"stale relative name", `<link rel="stylesheet" href="../css/main.DEADBEEF.css">`, true},
		{"stale after final", `<link href="/css/main.cafebabe.css"><link href="/css/main.0badf00d.css">`, true},
		{"truncated at end", `<link href="/css/main.dead`, false},
		{"other extension", `<script src="/js/main.deadbeef.js"></script>`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mayNeedCSSLinkRewrite([]byte(tt.html), markers); got != tt.want {
				t.Fatalf("mayNeedCSSLinkRewrite(%q) = %t, want %t", tt.html, got, tt.want)
			}
		})
	}
	if !mayNeedCSSLinkRewrite([]byte("x"), finalCSSMarkers([]finalCSSReplacement{{destination: "odd"}})) {
		t.Fatal("an unrecognized destination must fall back to the full rewrite")
	}
}

func TestRewriteOutputCSSLinks_ManyFilesMatchesSerialResult(t *testing.T) {
	output := t.TempDir()
	root, err := os.OpenRoot(output)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	changes := []finalCSSReplacement{{
		matcher:     regexp.MustCompile(`^css/theme\.[0-9a-f]{8}\.css$`),
		destination: "css/theme.cafebabe.css",
	}}
	const current = `<link rel="stylesheet" href="/css/theme.cafebabe.css"><p>ok</p>`
	const stale = `<link rel="stylesheet" href="/css/theme.deadbeef.css"><p>ok</p>`
	const total = 200
	staleCount := 0
	for i := 0; i < total; i++ {
		dir := fmt.Sprintf("p%03d", i)
		if err := root.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		content := current
		if i%3 == 0 {
			content = stale
			staleCount++
		}
		if err := root.WriteFile(dir+"/index.html", []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	result, err := rewriteOutputCSSLinks(root, output, changes, finalCSSLinkCache{}, true)
	if err != nil {
		t.Fatal(err)
	}
	if result.checked != total {
		t.Errorf("checked = %d, want %d", result.checked, total)
	}
	if len(result.updatedHTMLHashes) != staleCount {
		t.Errorf("rewritten = %d, want %d", len(result.updatedHTMLHashes), staleCount)
	}
	if result.bytesRead != int64(staleCount*len(stale)+(total-staleCount)*len(current)) {
		t.Errorf("bytesRead = %d", result.bytesRead)
	}
	for i := 0; i < total; i++ {
		assertFinalCSSLink(t, root, fmt.Sprintf("p%03d/index.html", i), current)
	}
}
