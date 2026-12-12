package plugins

import (
	"os"
	"strings"
	"testing"
)

func TestKubernetesLab_ArticleFixture(t *testing.T) {
	input, err := os.ReadFile("../../tools/kubernetes-labs/article/pages/selector.md")
	if err != nil {
		t.Fatal(err)
	}
	renderer := NewRenderMarkdownPlugin()
	markdown, err := renderer.doRender(string(input))
	if err != nil {
		t.Fatal(err)
	}
	html, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render live fixture: live=%v err=%v", live, err)
	}
	for _, tag := range []string{"<markata-k8s-action", "<markata-k8s-view"} {
		if got := strings.Count(html, tag); got != 3 {
			t.Fatalf("got %d %s elements", got, tag)
		}
	}
	for _, forbidden := range []string{"language-k8s-", "apiVersion", "markata/http", "<script"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("unexpected %s in article", forbidden)
		}
	}
	if _, _, err := renderLabFences(strings.Replace(markdown, "replicas: 2", "replicas: 20", 1)); err == nil {
		t.Error("accepted modified inline fixture")
	}
}

func TestKubernetesLab_TopologyArticle(t *testing.T) {
	input, err := os.ReadFile("../../tools/kubernetes-labs/article/pages/topology.md")
	if err != nil {
		t.Fatal(err)
	}
	renderer := NewRenderMarkdownPlugin()
	markdown, err := renderer.doRender(string(input))
	if err != nil {
		t.Fatal(err)
	}
	html, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render live topology fixture: live=%v err=%v", live, err)
	}
	if got := strings.Count(html, "<markata-k8s-topology"); got != 3 {
		t.Fatalf("got %d topology elements, want 3", got)
	}
	for _, expected := range []string{
		"Simulated cluster · healthy",
		"Simulated cluster · incident",
		"data-operation=\"start\"",
		"data-operation=\"request\"",
		"data-control=\"Start cluster\" data-operation=\"start\" aria-disabled=\"true\">Start cluster</span>",
		"data-phase data-state=\"idle\">Idle</span>",
		"data-topology-status role=\"status\" aria-live=\"polite\"",
		"Interactive controls require JavaScript.",
		"NodePort · 80 → 8080 · 31003",
		"Fixture expectation: app: web matches the web workload.",
		"Fixture expectation: app: missing matches no web Pods.",
		"Pod labels and per-Pod EndpointSlice targets are not exposed.",
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("rendered topology is missing %q", expected)
		}
	}
	for _, forbidden := range []string{"language-k8s-", "apiVersion", "markata/http", "<script"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("unexpected %s in topology article", forbidden)
		}
	}
}

func TestKubernetesLab_FenceDiagnostics(t *testing.T) {
	const cluster = "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n"
	renderer := NewRenderMarkdownPlugin()
	for _, tc := range []struct{ name, source, want string }{
		{"duplicate", cluster + cluster, "fence 2: duplicate cluster"},
		{"unknown", "```k8s-view\ncluster: other\n```", "fence 1: unknown cluster"},
		{"unknown topology cluster", "```k8s-topology\ncluster: other\n```", "fence 1: unknown cluster"},
		{"unresolved action", "```k8s-action\ncluster: other\noperation: request\n```", "fence 1: unknown cluster"},
		{"unknown operation", cluster + "```k8s-action\ncluster: demo\noperation: exec\n```", "expected request or repair-selector"},
		{"action-only cluster", cluster + "```k8s-action\ncluster: demo\noperation: request\n```", "needs a k8s-view or k8s-topology fence to start it"},
		{"definition-only cluster", cluster, "is not referenced by a view or action"},
		{"unknown field", cluster + "```k8s-view\ncluster: demo\nimage: test\n```", "field image not found"},
		{"unknown topology field", cluster + "```k8s-topology\ncluster: demo\nimage: test\n```", "field image not found"},
		{"injected name", strings.Replace(cluster, "name: demo", "name: '<button>'", 1), "invalid cluster name"},
		{"third cluster", cluster + strings.ReplaceAll(cluster, "demo", "two") + strings.ReplaceAll(cluster, "demo", "three"), "maximum two"},
		{"extra document", strings.Replace(cluster, "selector-match\n", "selector-match\n---\nfoo: bar\n", 1), "trailing YAML"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html, err := renderer.doRender(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			body, live, err := renderLabFences(html)
			if err == nil || !strings.Contains(err.Error(), tc.want) || body != "" || live {
				t.Errorf("got body %q, live=%v, err=%v, want %s", body, live, err, tc.want)
			}
		})
	}
}

func TestKubernetesLab_ForwardViewCanStartActionCluster(t *testing.T) {
	input := "```k8s-view\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: request\n```\n```k8s-cluster\nname: demo\nfixture: selector-match\n```"
	renderer := NewRenderMarkdownPlugin()
	markdown, err := renderer.doRender(input)
	if err != nil {
		t.Fatal(err)
	}
	body, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render forward references: live=%v err=%v", live, err)
	}
	if !strings.Contains(body, `<markata-k8s-view data-cluster="demo" data-fixture="selector-match">`) ||
		!strings.Contains(body, `<markata-k8s-action data-cluster="demo" data-fixture="selector-match" data-operation="request">`) ||
		!strings.Contains(body, `<span data-reason>Interactive controls require JavaScript.</span>`) {
		t.Fatalf("forward references were not resolved: %s", body)
	}
}

func TestKubernetesLab_TopologyCanStartActionCluster(t *testing.T) {
	input := "```k8s-topology\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: repair-selector\n```\n```k8s-cluster\nname: demo\nfixture: selector-mismatch\n```"
	renderer := NewRenderMarkdownPlugin()
	markdown, err := renderer.doRender(input)
	if err != nil {
		t.Fatal(err)
	}
	body, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render topology-started action cluster: live=%v err=%v", live, err)
	}
	if !strings.Contains(body, `<markata-k8s-topology data-cluster="demo" data-fixture="selector-mismatch">`) ||
		!strings.Contains(body, `<markata-k8s-action data-cluster="demo" data-fixture="selector-mismatch" data-operation="repair-selector">`) {
		t.Fatalf("topology and action references were not resolved: %s", body)
	}
}

func TestKubernetesLab_TitleAndLiteralFence(t *testing.T) {
	renderer := NewRenderMarkdownPlugin()
	md := "```k8s-view\ncluster: demo\ntitle: 'A <tag> & B'\n```\n\n```k8s-cluster\nname: demo\nfixture: selector-match\n```"
	raw, err := renderer.doRender(md)
	if err != nil {
		t.Fatal(err)
	}
	html, _, err := renderLabFences(raw)
	if err != nil || !strings.Contains(html, "A &lt;tag&gt; &amp; B") {
		t.Fatalf("%s: %v", html, err)
	}
	raw, err = renderer.doRender("````markdown\n" + md + "\n````")
	if err != nil {
		t.Fatal(err)
	}
	html, live, err := renderLabFences(raw)
	if err != nil || live || html != raw {
		t.Fatal("literal fence example activated a lab")
	}
	for _, plugin := range DefaultPlugins() {
		if plugin.Name() == kubernetesLabHook {
			t.Fatal("experimental renderer enabled by default")
		}
	}
}
