package plugins

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestFindDuplicateSEOTemplates flags site templates copied from the old
// post.html, which now print canonical and social tags twice.
func TestFindDuplicateSEOTemplates(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"post.html":          `{% extends "base.html" %}{% block meta %}<link rel="canonical" href="{{ config.url }}{{ post.href }}">{% endblock %}`,
		"layouts/blog.html":  `{% extends "base.html" %}{% block meta %}<link rel="canonical" href="{{ config.url }}{{post.href}}">{% endblock %}`,
		"opted-out.html":     `{% extends "base.html" %}{% block seo_meta %}{% endblock %}<link rel="canonical" href="{{ config.url }}{{ post.href }}">`,
		"feed.html":          `{% extends "base.html" %}<link rel="canonical" href="{{ config.url }}/{{ feed.slug }}/">`,
		"partials/x.html":    `<link rel="canonical" href="{{ config.url }}{{ post.href }}">`,
		"layouts/clean.html": `{% extends "base.html" %}{% block content %}{{ body }}{% endblock %}`,
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := findDuplicateSEOTemplates(dir)
	want := []string{"layouts/blog.html", "post.html"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findDuplicateSEOTemplates = %v, want %v", got, want)
	}
	if found := findDuplicateSEOTemplates("../themes/default/templates"); len(found) != 0 {
		t.Fatalf("built-in templates must not trigger the warning: %v", found)
	}
	if found := findDuplicateSEOTemplates("../../templates"); len(found) != 0 {
		t.Fatalf("repository templates must not trigger the warning: %v", found)
	}
}
