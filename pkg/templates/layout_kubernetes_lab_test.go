package templates

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"

	"github.com/PuerkitoBio/goquery"
)

// TestLayouts_KubernetesLabHostContract checks that every page layout hosts
// Kubernetes labs the way post.html does: one scope root around the body and
// the lab module, without replacing the base head metadata.
func TestLayouts_KubernetesLabHostContract(t *testing.T) {
	layouts := map[string][]string{
		"../../templates":             {"post.html", "layouts/docs.html", "layouts/blog.html", "layouts/landing.html", "layouts/bare.html"},
		"../themes/default/templates": {"post.html", "layouts/docs.html", "layouts/landing.html", "layouts/bare.html"},
	}
	const lab = `<markata-k8s-job data-cluster="batch"></markata-k8s-job>`
	for dir, names := range layouts {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			for _, live := range []bool{true, false} {
				t.Run(dir+"/"+name+"/live="+map[bool]string{true: "yes", false: "no"}[live], func(t *testing.T) {
					title := "Lab"
					description := "A lab page"
					post := &models.Post{
						Title: &title, Description: &description, Slug: "lab", Href: "/lab/",
						Extra: map[string]interface{}{"has_kubernetes_lab": live},
					}
					rendered, err := engine.Render(name, NewContext(post, "<p>Intro.</p>"+lab, &models.Config{Title: "Site"}))
					if err != nil {
						t.Fatal(err)
					}
					doc, err := goquery.NewDocumentFromReader(strings.NewReader(rendered))
					if err != nil {
						t.Fatal(err)
					}
					if doc.Find("head title").Length() != 1 || doc.Find(`head meta[name="description"]`).Length() != 1 {
						t.Fatalf("layout must keep the base title and description: %s", rendered)
					}
					scopes := doc.Find("[data-markata-k8s-scope]")
					module := doc.Find(`script[type="module"][src="/assets/kubernetes-lab/article.mjs"]`)
					styles := doc.Find(`link[rel="stylesheet"][href="/assets/kubernetes-lab/article.css"]`)
					if !live {
						if scopes.Length()+module.Length()+styles.Length() != 0 {
							t.Fatalf("pages without live labs must not load lab assets: %s", rendered)
						}
						return
					}
					if scopes.Length() != 1 || module.Length() != 1 || styles.Length() != 1 {
						t.Fatalf("want one scope root, module and stylesheet; got %d, %d, %d", scopes.Length(), module.Length(), styles.Length())
					}
					if scopes.Find("markata-k8s-job").Length() != 1 {
						t.Fatal("the scope root must wrap the rendered body")
					}
				})
			}
		}
	}
}
