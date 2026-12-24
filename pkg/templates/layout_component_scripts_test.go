package templates

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"

	"github.com/PuerkitoBio/goquery"
)

// bodyRenderingTemplates lists every template, per tree, that renders a post
// body and therefore must load the body-dependent component scripts.
var bodyRenderingTemplates = map[string][]string{
	"../../templates":             {"post.html", "layouts/docs.html", "layouts/blog.html", "layouts/landing.html", "layouts/bare.html"},
	"../themes/default/templates": {"post.html", "home.html", "layouts/docs.html", "layouts/landing.html", "layouts/bare.html"},
}

// TestLayouts_ComponentScriptParity renders every body-rendering template
// with each interactive component and checks that its enhancer is linked.
// The docs layout used to omit sortable-tables.js and md-3d-model.js, so
// tables did not sort, md-table had no search box, and the STL viewer button
// did nothing (spec/spec/LAYOUTS.md).
func TestLayouts_ComponentScriptParity(t *testing.T) {
	const stl = `<div class="md-3d-model" data-markata-stl-model data-markata-model data-model-format="stl"><button class="md-3d-model-trigger" type="button">Load interactive 3D view</button></div>`
	const table = `<div class="md-table"><table><thead><tr><th>A</th></tr></thead><tbody><tr><td>1</td></tr></tbody></table></div>`
	const checklist = `<div class="md-checklist" data-id="steps"><ul><li><input disabled="" type="checkbox"> Todo</li></ul></div>`

	components := []struct {
		name   string
		body   string
		extra  map[string]interface{}
		script string
	}{
		{"sortable table and md-table search", table, nil, "js/sortable-tables"},
		{"STL 3D model", stl, nil, "js/md-3d-model"},
		{"interactive checklist", checklist, map[string]interface{}{"needs_md_checklists": true}, "js/markdown-checklists"},
	}

	for dir, names := range bodyRenderingTemplates {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			for _, component := range components {
				t.Run(dir+"/"+name+"/"+component.name, func(t *testing.T) {
					scripts := renderScriptSources(t, engine, name, "<p>Intro.</p>"+component.body, component.extra)
					if countContaining(scripts, component.script) != 1 {
						t.Fatalf("%s must link %s exactly once; scripts: %v", name, component.script, scripts)
					}
				})
			}
			t.Run(dir+"/"+name+"/plain page", func(t *testing.T) {
				scripts := renderScriptSources(t, engine, name, "<p>Plain prose.</p>", nil)
				for _, component := range components {
					if countContaining(scripts, component.script) != 0 {
						t.Fatalf("%s must not link %s without the component; scripts: %v", name, component.script, scripts)
					}
				}
			})
		}
	}
}

func renderScriptSources(t *testing.T, engine *Engine, name, body string, extra map[string]interface{}) []string {
	t.Helper()
	title := "Components"
	description := "A component page"
	post := &models.Post{
		Title: &title, Description: &description, Slug: "components", Href: "/components/",
		Extra: map[string]interface{}{},
	}
	for key, value := range extra {
		post.Extra[key] = value
	}
	rendered, err := engine.Render(name, NewContext(post, body, &models.Config{Title: "Site"}))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rendered))
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	doc.Find("script[src]").Each(func(_ int, script *goquery.Selection) {
		src, _ := script.Attr("src")
		sources = append(sources, src)
	})
	return sources
}

func countContaining(values []string, needle string) int {
	count := 0
	for _, value := range values {
		if strings.Contains(value, needle) {
			count++
		}
	}
	return count
}

// TestLayouts_PrivatePostsLoadDecryptedComponentScripts checks private posts.
// Their body is ciphertext until the browser decrypts it, so markers such as
// <table> or data-markata-stl-model are not visible to the template. Tables,
// 3D models and live Kubernetes labs must still get their enhancers.
func TestLayouts_PrivatePostsLoadDecryptedComponentScripts(t *testing.T) {
	const ciphertext = `<div class="encrypted-content" data-encrypted="true" data-ciphertext="b64..."></div>`
	for dir, names := range bodyRenderingTemplates {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			t.Run(dir+"/"+name, func(t *testing.T) {
				rendered := renderPrivate(t, engine, name, ciphertext, map[string]interface{}{"has_kubernetes_lab": true})
				for _, script := range []string{"js/sortable-tables", "js/md-3d-model", "/assets/kubernetes-lab/article.mjs"} {
					if !strings.Contains(rendered, script) {
						t.Errorf("private post must load %s", script)
					}
				}
				if !strings.Contains(rendered, `href="/assets/kubernetes-lab/article.css"`) {
					t.Error("private post with a live lab must load the lab stylesheet")
				}
				if withoutLab := renderPrivate(t, engine, name, ciphertext, nil); strings.Contains(withoutLab, "kubernetes-lab") {
					t.Error("private post without a live lab must not load lab assets")
				}
			})
		}
	}
}

func renderPrivate(t *testing.T, engine *Engine, name, body string, extra map[string]interface{}) string {
	t.Helper()
	title := "Secret"
	post := &models.Post{Title: &title, Slug: "secret", Href: "/secret/", Private: true, Extra: map[string]interface{}{}}
	for key, value := range extra {
		post.Extra[key] = value
	}
	rendered, err := engine.Render(name, NewContext(post, body, &models.Config{Title: "Site"}))
	if err != nil {
		t.Fatal(err)
	}
	return rendered
}
