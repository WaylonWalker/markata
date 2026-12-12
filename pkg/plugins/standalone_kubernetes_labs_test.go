package plugins

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"
)

func labMarkdown(kind, body string) string {
	return "```k8s-" + kind + "\n" + body + "\n```\n\n"
}

func standaloneLabExample() string {
	return labMarkdown("cluster", "name: demo\nfixture: selector-match") +
		labMarkdown("view", "cluster: demo\ntitle: '<safe & title> :lucide-heart:'")
}

func TestStandaloneKubernetesLabs_AppearanceAssets(t *testing.T) {
	appearance, err := BuildStandaloneAppearance()
	if err != nil {
		t.Fatal(err)
	}
	result, err := RenderStandalone(standaloneLabExample(), StandaloneOptions{KubernetesLabs: "interactive"})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, asset := range result.Assets {
		if !strings.HasPrefix(asset.ID, standaloneLabAssetPrefix) {
			continue
		}
		count++
		if !bytes.Equal(appearance.Assets[asset.ID], []byte(asset.Content)) {
			t.Fatalf("export missing or changed %s", asset.ID)
		}
	}
	if count != 4 {
		t.Fatalf("wanted all four lab assets, got %d", count)
	}
	for _, name := range append(appearance.Styles, appearance.Scripts...) {
		if strings.HasPrefix(name, standaloneLabAssetPrefix) {
			t.Fatalf("appearance eagerly loads %s", name)
		}
	}
}

func TestStandaloneKubernetesLabs_AllFencesBypassChrome(t *testing.T) {
	for _, kind := range []string{"cluster", "view", "topology", "action", "readiness", "workspace", "yaml", "kubectl", "traffic", "future"} {
		t.Run(kind, func(t *testing.T) {
			r, err := RenderStandalone("```k8s-"+kind+"\n<inert>\n```", StandaloneOptions{})
			if err != nil {
				t.Fatal(err)
			}
			want := "<pre><code class=\"language-k8s-" + kind + "\">&lt;inert&gt;\n</code></pre>\n"
			if r.HTML != want {
				t.Fatalf("off fence changed or acquired chrome:\ngot %s\nwant %s", r.HTML, want)
			}
		})
	}
}

func TestStandaloneKubernetesLabs_OffBaseline(t *testing.T) {
	source := "Before.\n\n```k8s-cluster\nsource: {path: /never/read}\n```\n\n```k8s-view\ninvalid: [\n```\n\nAfter."
	r, err := RenderStandalone(source, StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := "<p>Before.</p>\n<pre><code class=\"language-k8s-cluster\">source: {path: /never/read}\n</code></pre>\n<pre><code class=\"language-k8s-view\">invalid: [\n</code></pre>\n<p>After.</p>\n"
	if r.HTML != want {
		t.Fatalf("default-off baseline changed:\ngot %q\nwant %q", r.HTML, want)
	}
	for _, a := range r.Assets {
		if strings.HasPrefix(a.ID, "assets/kubernetes-lab/") {
			t.Fatalf("default off emitted lab asset %s", a.ID)
		}
	}
	explicit, err := RenderStandalone(source, StandaloneOptions{KubernetesLabs: "off"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(explicit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("omitted and explicit off results differ byte-for-byte")
	}
}

func TestStandaloneKubernetesLabs_Modes(t *testing.T) {
	for _, mode := range []string{"off", "static", "interactive"} {
		t.Run(mode, func(t *testing.T) {
			r, err := RenderStandalone(standaloneLabExample(), StandaloneOptions{KubernetesLabs: mode})
			if err != nil {
				t.Fatal(err)
			}
			if r.Features["kubernetes_labs"] != (mode != "off") || r.Features["kubernetes_labs_error"] {
				t.Fatalf("unexpected features %v", r.Features)
			}
			if mode == "off" {
				if strings.Contains(r.HTML, "data-markata-k8s-scope") {
					t.Fatal("off emitted a scope")
				}
				return
			}
			for _, want := range []string{`<div data-markata-k8s-scope>`, "&lt;safe &amp; title&gt; :lucide-heart:"} {
				if !strings.Contains(r.HTML, want) {
					t.Fatalf("missing %q in %s", want, r.HTML)
				}
			}
			if r.Features["code"] || r.Features["tables"] || strings.Contains(r.BodyEndHTML, "sortable-tables") || strings.Contains(r.BodyEndHTML, "code-chrome") {
				t.Fatal("lab fallbacks triggered unrelated enhancements")
			}
			if mode == "static" {
				assertStaticLabAllowlist(t, r.HTML)
				if !strings.Contains(r.HTML, "Recorded selector evidence, not live") {
					t.Fatal("static fallback must label recorded evidence")
				}
				if r.BodyEndHTML != "" {
					t.Fatal("static labs must not request scripts")
				}
			} else if !strings.Contains(r.HTML, "<markata-k8s-view") {
				t.Fatal("interactive lab lacks live component")
			}
		})
	}
	if _, err := RenderStandalone("", StandaloneOptions{KubernetesLabs: "STATIC"}); err == nil {
		t.Fatal("invalid mode accepted")
	}
	for _, mode := range []string{"static", "interactive"} {
		r, err := RenderStandalone("ordinary prose", StandaloneOptions{KubernetesLabs: mode})
		if err != nil || r.Features["kubernetes_labs"] || r.Features["kubernetes_labs_error"] || strings.Contains(r.HTML, "data-markata-k8s-scope") {
			t.Fatalf("empty lab group changed output: %v, %v", r, err)
		}
	}
}

func TestStandaloneKubernetesLabs_OneFallbackPerFence(t *testing.T) {
	source := standaloneLabExample() + labMarkdown("topology", "cluster: demo\ntitle: Topology fallback")
	for _, mode := range []string{"static", "interactive"} {
		t.Run(mode, func(t *testing.T) {
			r, err := RenderStandalone(source, StandaloneOptions{KubernetesLabs: mode})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(r.HTML, "<figure") != 2 || strings.Count(r.HTML, "&lt;safe &amp; title&gt;") != 1 || strings.Count(r.HTML, "Topology fallback") != 1 {
				t.Fatalf("each visible fence must emit exactly one fallback: %s", r.HTML)
			}
			if mode == "interactive" {
				if strings.Contains(r.HTML, `class="k8s-static"`) || strings.Count(r.HTML, "<markata-k8s-") != 2 {
					t.Fatalf("interactive components must not have duplicate static figures: %s", r.HTML)
				}
			} else if strings.Count(r.HTML, `class="k8s-static"`) != 2 || strings.Contains(r.HTML, "<markata-k8s-") {
				t.Fatalf("static mode must emit only its read-only fallback: %s", r.HTML)
			}
		})
	}
}

func assertStaticLabAllowlist(t *testing.T, body string) {
	t.Helper()
	elements := strings.Fields("div figure figcaption section p strong small span h3 h4 dl dt dd ol ul li table caption thead tbody tr th td pre code details summary")
	attrs := strings.Fields("class id role aria-label aria-labelledby aria-describedby aria-hidden open scope colspan data-markata-k8s-scope")
	allowed := func(list []string, value string) bool {
		for _, item := range list {
			if item == value {
				return true
			}
		}
		return false
	}
	z := xhtml.NewTokenizer(strings.NewReader(body))
	for {
		kind := z.Next()
		if kind == xhtml.ErrorToken {
			return
		}
		if kind != xhtml.StartTagToken && kind != xhtml.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		if !allowed(elements, tag.Data) {
			t.Fatalf("static lab contains forbidden element %s", tag.Data)
		}
		for _, attr := range tag.Attr {
			if !allowed(attrs, attr.Key) {
				t.Fatalf("static lab contains forbidden attribute %s", attr.Key)
			}
		}
	}
}

func TestStandaloneKubernetesLabs_DiagnosticsAndAtomicity(t *testing.T) {
	cases := []struct{ name, kind, body, code string }{
		{"byte limit", "view", strings.Repeat("x", 8193), "limit-exceeded"},
		{"unknown fence", "future", "password: never-echo-this", "unsupported-fence"},
		{"reserved traffic", "traffic", "cluster: demo", "unsupported-fence"},
		{"source", "cluster", "name: remote\nsource: {path: never-echo-this}", "source-not-supported"},
		{"null source", "cluster", "name: remote\nsource: null", "source-not-supported"},
		{"source before kind", "cluster", "source: null\nfixture: never-echo-this", "source-not-supported"},
		{"unsupported fixture", "cluster", "name: other\nfixture: never-echo-this", "unsupported-kind"},
		{"unsupported resource", "cluster", "name: other\n---\nkind: Secret\n---\nkind: Service", "unsupported-kind"},
		{"operation", "action", "cluster: demo\noperation: never-echo-this", "invalid-action"},
		{"operation fixture", "action", "cluster: demo\noperation: repair-selector", "invalid-action"},
		{"missing reference", "view", "cluster: missing", "unresolved-reference"},
		{"YAML", "view", "never-echo-this: [", "invalid-manifest"},
		{"source malformed", "cluster", "source: [", "invalid-manifest"},
		{"schema", "view", "cluster: demo\npassword: never-echo-this", "invalid-manifest"},
		{"duplicate", "cluster", "name: demo\nfixture: selector-match", "invalid-manifest"},
		{"duplicate key", "view", "cluster: demo\ncluster: demo", "invalid-manifest"},
		{"invalid name", "view", "cluster: UPPERCASE", "invalid-manifest"},
	}
	for _, mode := range []string{"static", "interactive"} {
		for _, tt := range cases {
			t.Run(mode+"/"+tt.name, func(t *testing.T) {
				source := "Before.\n\n" + standaloneLabExample() + "Between.\n\n" + labMarkdown(tt.kind, tt.body) + "After."
				r, err := RenderStandalone(source, StandaloneOptions{KubernetesLabs: mode})
				if err != nil {
					t.Fatal(err)
				}
				if !r.Features["kubernetes_labs_error"] || r.Features["kubernetes_labs"] {
					t.Fatalf("incorrect diagnostic features: %v", r.Features)
				}
				for _, want := range []string{"<p>Before.</p>", "<p>Between.</p>", "<p>After.</p>", `data-k8s-diagnostic="` + tt.code + `" data-k8s-fence="3"`} {
					if !strings.Contains(r.HTML, want) {
						t.Fatalf("missing %q in %s", want, r.HTML)
					}
				}
				if strings.Count(r.HTML, `class="k8s-diagnostic"`) != 3 || strings.Count(r.HTML, `data-k8s-diagnostic="lab-group-rejected"`) != 2 {
					t.Fatalf("group is not atomic: %s", r.HTML)
				}
				for _, forbidden := range []string{"never-echo-this", "<markata-k8s-", "<figure", "<pre", "<script"} {
					if strings.Contains(r.HTML, forbidden) {
						t.Fatalf("rejected group leaked %q", forbidden)
					}
				}
				for _, a := range r.Assets {
					if strings.HasPrefix(a.ID, standaloneLabAssetPrefix) {
						t.Fatal("rejected group emitted lab assets")
					}
				}
			})
		}
	}
}

func TestStandaloneKubernetesLabs_ClusterLimit(t *testing.T) {
	source := standaloneLabExample()
	for _, name := range []string{"second", "third"} {
		source += labMarkdown("cluster", "name: "+name+"\nfixture: selector-match") + labMarkdown("view", "cluster: "+name)
	}
	r, err := RenderStandalone(source, StandaloneOptions{KubernetesLabs: "static"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.HTML, `data-k8s-diagnostic="limit-exceeded" data-k8s-fence="5"`) ||
		!strings.Contains(r.HTML, `data-k8s-diagnostic="unresolved-reference" data-k8s-fence="6"`) {
		t.Fatal(r.HTML)
	}
}

func TestStandaloneKubernetesLabs_FenceRoles(t *testing.T) {
	selector := labMarkdown("cluster", "name: demo\nfixture: selector-match")
	readiness := labMarkdown("cluster", "name: baseline\nfixture: readiness-probe") +
		labMarkdown("cluster", "name: probe\nfixture: readiness-probe")
	comparison := labMarkdown("readiness", "baseline: baseline\nprobe: probe")
	cases := []struct {
		name, source, component string
		valid                   bool
	}{
		{"topology", selector + labMarkdown("topology", "cluster: demo"), "markata-k8s-topology", true},
		{"request", standaloneLabExample() + labMarkdown("action", "cluster: demo\noperation: request"), "markata-k8s-action", true},
		{"repair", labMarkdown("cluster", "name: demo\nfixture: selector-mismatch") + labMarkdown("view", "cluster: demo") + labMarkdown("action", "cluster: demo\noperation: repair-selector"), "markata-k8s-action", true},
		{"workspace", selector + labMarkdown("workspace", "cluster: demo\nfixture: selector-match"), `data-part="all"`, true},
		{"map", selector + labMarkdown("workspace", "cluster: demo\nfixture: selector-match\npart: map"), `data-part="map"`, true},
		{"yaml", standaloneLabExample() + labMarkdown("yaml", "cluster: demo\nfixture: selector-match"), `data-part="editor"`, true},
		{"kubectl", standaloneLabExample() + labMarkdown("kubectl", "cluster: demo\nfixture: selector-match"), `data-part="terminal"`, true},
		{"readiness", readiness + comparison, "markata-k8s-readiness", true},
		{"mirror", readiness + comparison + labMarkdown("view", "cluster: baseline"), `data-readonly`, true},
		{"readiness request", readiness + comparison + labMarkdown("action", "cluster: probe\noperation: request"), "markata-k8s-action", true},
		{"action cannot start", selector + labMarkdown("action", "cluster: demo\noperation: request"), "", false},
		{"unreferenced", selector, "", false},
		{"unowned mirror", labMarkdown("cluster", "name: demo\nfixture: readiness-probe") + labMarkdown("view", "cluster: demo"), "", false},
		{"wrong readiness fixture", selector + labMarkdown("readiness", "baseline: demo\nprobe: missing"), "", false},
		{"readiness topology", readiness + comparison + labMarkdown("topology", "cluster: probe"), "", false},
		{"readiness workspace", readiness + comparison + labMarkdown("workspace", "cluster: probe\nfixture: selector-match"), "", false},
		{"conflicting lanes", readiness + comparison + labMarkdown("readiness", "baseline: probe\nprobe: baseline"), "", false},
	}
	for _, mode := range []string{"static", "interactive"} {
		for _, tt := range cases {
			t.Run(mode+"/"+tt.name, func(t *testing.T) {
				r, err := RenderStandalone(tt.source, StandaloneOptions{KubernetesLabs: mode})
				if err != nil {
					t.Fatal(err)
				}
				if r.Features["kubernetes_labs"] != tt.valid || r.Features["kubernetes_labs_error"] == tt.valid {
					t.Fatalf("unexpected validation: %v\n%s", r.Features, r.HTML)
				}
				if !tt.valid {
					return
				}
				if mode == "static" {
					assertStaticLabAllowlist(t, r.HTML)
					if r.BodyEndHTML != "" {
						t.Fatal("fallback activated a script")
					}
					if (tt.name == "yaml" || tt.name == "workspace") && !strings.Contains(r.HTML, "apiVersion: apps/v1") {
						t.Fatal("static editor lost its fixed YAML description")
					}
				} else if !strings.Contains(r.HTML, tt.component) || strings.Contains(r.HTML, "JavaScript is required") || strings.Contains(r.HTML, "require JavaScript") {
					t.Fatalf("missing component or misleading fallback: %s", r.HTML)
				}
			})
		}
	}
}

func TestStandaloneKubernetesLabs_InlineFixtureAndIsolation(t *testing.T) {
	var fixtures map[string][2]any
	if err := json.Unmarshal(labFixtureJSON, &fixtures); err != nil {
		t.Fatal(err)
	}
	var source strings.Builder
	source.WriteString("name: demo\n")
	for _, resource := range fixtures["selector-match"] {
		data, err := json.Marshal(resource)
		if err != nil {
			t.Fatal(err)
		}
		source.WriteString("---\n" + string(data) + "\n")
	}
	renderer := NewStandaloneRenderer(StandaloneOptions{KubernetesLabs: "static"})
	for _, input := range []string{
		labMarkdown("cluster", source.String()) + labMarkdown("view", "cluster: demo"),
		labMarkdown("view", "cluster: demo"),
		standaloneLabExample(),
	} {
		got, err := renderer.Render(input)
		if err != nil {
			t.Fatal(err)
		}
		want, err := RenderStandalone(input, StandaloneOptions{KubernetesLabs: "static"})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatal("warm renderer leaked group state")
		}
	}
	r, err := renderer.Render(labMarkdown("cluster", source.String()) + labMarkdown("view", "cluster: demo"))
	if err != nil || !r.Features["kubernetes_labs"] {
		t.Fatalf("admitted inline fixtures failed: %v, %v", r, err)
	}
}

func TestStandaloneKubernetesLabs_Assets(t *testing.T) {
	for _, inline := range []bool{false, true} {
		for _, omit := range []bool{false, true} {
			options := StandaloneOptions{KubernetesLabs: "interactive", InlineAssets: inline, OmitAssetContent: omit, AssetBase: "/prefix/"}
			r, err := RenderStandalone(standaloneLabExample(), options)
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, a := range r.Assets {
				if !strings.HasPrefix(a.ID, standaloneLabAssetPrefix) {
					continue
				}
				ids = append(ids, strings.TrimPrefix(a.ID, standaloneLabAssetPrefix))
				if !inline || omit {
					if a.URL != "/prefix/"+a.ID || (omit && a.Content != "") {
						t.Fatalf("incorrect linked lab asset %+v", a)
					}
					if a.Kind == "resource" && a.tag(options) != "" {
						t.Fatal("resource emitted a tag")
					}
				} else {
					tag := a.tag(options)
					start, end := strings.Index(tag, ">")+1, strings.LastIndex(tag, "</")
					if start == 0 || end < start || tag[start:end] != a.Content {
						t.Fatalf("CSP content mismatch for %s", a.ID)
					}
					if a.Kind == "script" && (!a.Module || !strings.Contains(r.BodyEndHTML, tag)) {
						t.Fatal("lab script must be an emitted module")
					}
					if strings.HasSuffix(a.ID, "engine.mjs") {
						notices, err := labAssets.ReadFile("kubernetes_lab_assets/LICENSES.txt")
						if err != nil {
							t.Fatal(err)
						}
						prefix := "// " + strings.ReplaceAll(string(notices), "\n", "\n// ") + "\n"
						prefix = labClosingTagPattern.ReplaceAllString(prefix, `<\/$1`)
						if !strings.HasPrefix(a.Content, prefix) || !strings.Contains(a.Content, "globalThis.markataKubernetesEngine = { version: 1, openLab:") {
							t.Fatal("inline engine lacks full leading notices or shared global")
						}
					}
				}
			}
			want := []string{"article.css", "article.mjs", "engine.mjs", "LICENSES.txt"}
			if inline && !omit {
				want = []string{"article.css", "engine.mjs", "article.mjs"}
			}
			if !reflect.DeepEqual(ids, want) {
				t.Fatalf("asset order: %v, want %v", ids, want)
			}
		}
	}
	r, err := RenderStandalone(standaloneLabExample(), StandaloneOptions{KubernetesLabs: "interactive"})
	if err != nil || !strings.Contains(r.HeadHTML, "/markata-assets/assets/kubernetes-lab/article.css") {
		t.Fatalf("default asset prefix: %v, %v", r, err)
	}
}

func TestStandaloneKubernetesLabs_Capabilities(t *testing.T) {
	caps := GetStandaloneCapabilities()
	if !reflect.DeepEqual(caps.KubernetesLabsModes, []string{"off", "static", "interactive"}) {
		t.Fatalf("advertise all implemented embedded runtime modes: %v", caps.KubernetesLabsModes)
	}
}
