package plugins

import (
	"fmt"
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

func TestKubernetesLab_WorkspaceFenceIsStrictAndStatic(t *testing.T) {
	input := "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n\n```k8s-workspace\ncluster: demo\nfixture: selector-match\n```"
	renderer := NewRenderMarkdownPlugin()
	markdown, err := renderer.doRender(input)
	if err != nil {
		t.Fatal(err)
	}
	rendered, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render workspace: live=%v err=%v", live, err)
	}
	for _, expected := range []string{"<markata-k8s-workspace", "Original YAML", "data-editor", "data-op=\"apply\"", "data-config-state", "data-deployment", "data-replicaset", "data-endpoints", "Actual snapshots", "kubectl get pods", "JavaScript is required"} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("workspace output missing %q", expected)
		}
	}
	for _, invalid := range []string{
		strings.Replace(input, "cluster: demo\nfixture: selector-match", "cluster: demo\nfixture: selector-match\nunsupported: true", 1),
		strings.Replace(input, "k8s-workspace\ncluster: demo\nfixture: selector-match", "k8s-workspace\ncluster: demo\nfixture: readiness-probe", 1),
	} {
		invalidHTML, renderErr := renderer.doRender(invalid)
		if renderErr != nil {
			t.Fatal(renderErr)
		}
		if _, _, err := renderLabFences(invalidHTML); err == nil {
			t.Errorf("accepted unsupported workspace definition: %s", invalid)
		}
	}
}

func TestKubernetesLab_IndependentWorkspaceFences(t *testing.T) {
	input := "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n" +
		"```k8s-workspace\ncluster: demo\nfixture: selector-match\npart: map\n```\n" +
		"```k8s-yaml\ncluster: demo\nfixture: selector-match\n```\n" +
		"```k8s-kubectl\ncluster: demo\nfixture: selector-match\n```\n" +
		"```k8s-topology\ncluster: demo\n```\n" +
		"```k8s-action\ncluster: demo\noperation: request\n```"
	renderer := NewRenderMarkdownPlugin()
	markdown, err := renderer.doRender(input)
	if err != nil {
		t.Fatal(err)
	}
	rendered, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render independent workspace fences: live=%v err=%v", live, err)
	}
	for _, expected := range []string{
		`<markata-k8s-workspace data-cluster="demo" data-fixture="selector-match" data-part="map">`,
		`<markata-k8s-workspace data-cluster="demo" data-fixture="selector-match" data-part="editor">`,
		`<markata-k8s-workspace data-cluster="demo" data-fixture="selector-match" data-part="terminal">`,
		`<markata-k8s-topology data-cluster="demo"`,
		`<markata-k8s-action data-cluster="demo"`,
	} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("independent workspace output missing %q", expected)
		}
	}
	workspaceParts := strings.Split(rendered, "</markata-k8s-workspace>")
	if len(workspaceParts) != 4 {
		t.Fatalf("got %d workspace component fragments, want map, editor, and terminal", len(workspaceParts)-1)
	}
	if strings.Contains(workspaceParts[0], "data-editor") || strings.Contains(workspaceParts[0], "data-command-input") || strings.Contains(workspaceParts[0], "k8s-workspace__steps") || strings.Contains(workspaceParts[0], "k8s-workspace__static-note") {
		t.Error("map-only workspace markup includes editor controls, terminal controls, or their workflow labels")
	}
	if !strings.Contains(workspaceParts[1], "data-editor") || !strings.Contains(workspaceParts[1], "data-original") || strings.Contains(workspaceParts[1], "data-deployment-state") || strings.Contains(workspaceParts[1], "data-command-input") {
		t.Error("YAML fence must own the edited and original YAML without map or terminal markup")
	}
	if !strings.Contains(workspaceParts[2], "data-command-input") || !strings.Contains(workspaceParts[2], "data-command-output") || strings.Contains(workspaceParts[2], "data-editor") || strings.Contains(workspaceParts[2], "data-deployment-state") || strings.Contains(workspaceParts[2], "data-original") {
		t.Error("kubectl fence must own command controls and output without map or YAML markup")
	}
	for _, invalid := range []string{
		strings.Replace(input, "fixture: selector-match\n```\n```k8s-kubectl", "fixture: selector-mismatch\n```\n```k8s-kubectl", 1),
		strings.Replace(input, "k8s-yaml\ncluster: demo\nfixture: selector-match", "k8s-yaml\ncluster: other\nfixture: selector-match", 1),
		strings.Replace(input, "k8s-kubectl\ncluster: demo\nfixture: selector-match", "k8s-kubectl\ncluster: demo\nfixture: selector-match\ncommand: arbitrary", 1),
	} {
		invalidHTML, renderErr := renderer.doRender(invalid)
		if renderErr != nil {
			t.Fatal(renderErr)
		}
		if _, _, renderErr = renderLabFences(invalidHTML); renderErr == nil {
			t.Errorf("accepted invalid independent workspace fence: %s", invalid)
		}
	}
}

func TestKubernetesLab_FixtureViewActionAdmissionMatrix(t *testing.T) {
	const cluster = "```k8s-cluster\nname: demo\nfixture: %s\n```\n"
	const readinessSupport = "```k8s-cluster\nname: healthy\nfixture: readiness-probe\n```\n" +
		"```k8s-readiness\nbaseline: healthy\nprobe: incident\n```\n" +
		"```k8s-cluster\nname: incident\nfixture: readiness-probe\n```\n"
	renderer := NewRenderMarkdownPlugin()
	tests := []struct {
		name, source, wantError string
	}{
		{"matching view", fmt.Sprintf(cluster, "selector-match") + "```k8s-view\ncluster: demo\n```", ""},
		{"matching topology", fmt.Sprintf(cluster, "selector-match") + "```k8s-topology\ncluster: demo\n```", ""},
		{"matching request action", fmt.Sprintf(cluster, "selector-match") + "```k8s-topology\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: request\n```", ""},
		{"matching workspace", fmt.Sprintf(cluster, "selector-match") + "```k8s-workspace\ncluster: demo\nfixture: selector-match\n```", ""},
		{"mismatch view", fmt.Sprintf(cluster, "selector-mismatch") + "```k8s-view\ncluster: demo\n```", ""},
		{"mismatch topology", fmt.Sprintf(cluster, "selector-mismatch") + "```k8s-topology\ncluster: demo\n```", ""},
		{"mismatch request action", fmt.Sprintf(cluster, "selector-mismatch") + "```k8s-topology\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: request\n```", ""},
		{"mismatch repair action", fmt.Sprintf(cluster, "selector-mismatch") + "```k8s-topology\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: repair-selector\n```", ""},
		{"mismatch workspace rejected", fmt.Sprintf(cluster, "selector-mismatch") + "```k8s-workspace\ncluster: demo\nfixture: selector-match\n```", "referenced cluster \"demo\" must use the selector-match fixture"},
		{"matching repair action rejected", fmt.Sprintf(cluster, "selector-match") + "```k8s-topology\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: repair-selector\n```", "repair-selector requires the selector-mismatch fixture"},
		{"readiness comparison", readinessSupport, ""},
		{"readiness view mirror", readinessSupport + "```k8s-view\ncluster: healthy\n```", ""},
		{"readiness request action", readinessSupport + "```k8s-action\ncluster: healthy\noperation: request\n```", ""},
		{"readiness topology rejected", readinessSupport + "```k8s-topology\ncluster: healthy\n```", `fixture "readiness-probe" is unsupported`},
		{"readiness workspace rejected", readinessSupport + "```k8s-workspace\ncluster: healthy\nfixture: selector-match\n```", `referenced cluster "healthy" must use the selector-match fixture`},
		{"readiness repair action rejected", readinessSupport + "```k8s-action\ncluster: healthy\noperation: repair-selector\n```", "repair-selector requires the selector-mismatch fixture"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			html, err := renderer.doRender(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = renderLabFences(html)
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("unexpected admission rejection: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("got error %v, want substring %q", err, tc.wantError)
			}
		})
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

func TestKubernetesLab_ReadinessArticle(t *testing.T) {
	input, err := os.ReadFile("../../tools/kubernetes-labs/article/pages/readiness.md")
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
		t.Fatalf("render live readiness fixture: live=%v err=%v", live, err)
	}
	for _, expected := range []string{
		`<markata-k8s-readiness data-baseline="healthy" data-probe="incident">`,
		"Two independent simulated clusters",
		"data-operation=\"fail-readiness\"",
		"data-operation=\"restore-readiness\"",
		"Reset experiment",
		`data-reset-tools data-available="false" aria-hidden="true" inert`,
		`aria-label="Probe lane cluster"`,
		`<dt>Readiness response</dt><dd><span data-probe>HTTP 200</span><small>Fixed in the reference lane</small></dd>`,
		`<dt>Pod Ready <small>Pod</small></dt>`,
		`<dt>Ready endpoints <small>EndpointSlice</small></dt>`,
		`<dt>Restarts <small>Pod</small></dt>`,
		"data-lane=\"baseline\"",
		"data-lane=\"probe\"",
		"data-uid-continuity",
		`data-action-reason="fail-readiness"`,
		"data-reset-reason",
		"<dt>Pod phase</dt>",
		"<dt>Pod UID (this cluster)</dt>",
		"<dt>Container restartCount</dt>",
		"Changed by Fail or Restore in this lane",
		"<dt>Latest request</dt><dd><span data-summary-result data-state=\"unsent\" aria-label=\"Not sent\">Not sent</span><small data-result data-state=\"unsent\" hidden>(ECONNREFUSED)</small></dd>",
		"<dt>Pod Ready condition</dt>",
		"<dt>EndpointSlice ready endpoints</dt>",
		"role=\"status\" aria-live=\"polite\"",
		"data-fallback",
		"Interactive controls require JavaScript.",
		"Stable within each cluster",
		"Healthy reference · read-only mirror",
		"Probe lane · read-only mirror",
		"data-readonly",
		"Read-only mirror. Start or change this cluster in the readiness comparison above.",
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("readiness article is missing %q", expected)
		}
	}
	if got := strings.Count(html, "<markata-k8s-view"); got != 2 {
		t.Fatalf("got %d compact readiness views, want 2", got)
	}
	for _, view := range strings.Split(html, "<markata-k8s-view") {
		if !strings.Contains(view, "data-readonly") {
			continue
		}
		viewHTML := strings.SplitN(view, "</markata-k8s-view>", 2)[0]
		if strings.Contains(viewHTML, `data-control="Start cluster"`) || strings.Contains(viewHTML, `<button`) {
			t.Errorf("read-only readiness mirror exposes a start control: %s", viewHTML)
		}
	}
	for _, forbidden := range []string{"language-k8s-", "apiVersion", "markata/http", "<button", "<script"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("unexpected %s in static readiness article", forbidden)
		}
	}
}

func TestKubernetesLab_TrafficFenceIsStaticAndSharesCluster(t *testing.T) {
	input := "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n" +
		"```k8s-view\ncluster: demo\n```\n" +
		"```k8s-traffic\ncluster: demo\ntitle: Request <history>\n```"
	renderer := NewRenderMarkdownPlugin()
	markdown, err := renderer.doRender(input)
	if err != nil {
		t.Fatal(err)
	}
	rendered, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render traffic fence: live=%v err=%v", live, err)
	}
	for _, expected := range []string{
		`<markata-k8s-traffic data-cluster="demo" data-fixture="selector-match">`,
		`<h3>Request &lt;history&gt;</h3>`,
		`data-traffic="one"`,
		`data-traffic="six"`,
		`data-traffic="reset"`,
		`data-traffic-history`,
		"UID and name",
		"Recorded examples · not live",
		"Answering Pod unknown",
	} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("rendered traffic fallback is missing %q", expected)
		}
	}
	if strings.Contains(rendered, "<button") || strings.Contains(rendered, "<script") || strings.Contains(rendered, "language-k8s-") {
		t.Fatalf("traffic fallback must retain prose without active controls or scripts: %s", rendered)
	}
}

func TestKubernetesLab_TrafficFenceDiagnostics(t *testing.T) {
	const cluster = "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n"
	const view = "```k8s-view\ncluster: demo\n```\n"
	renderer := NewRenderMarkdownPlugin()
	tests := []struct{ name, source, want string }{
		{"unknown cluster", "```k8s-traffic\ncluster: missing\n```", `unknown cluster "missing"`},
		{"traffic requires a start-capable view", cluster + "```k8s-traffic\ncluster: demo\n```", "has no start-capable"},
		{"unknown field", cluster + view + "```k8s-traffic\ncluster: demo\nimage: external\n```", "field image not found"},
		{"extra document", cluster + view + "```k8s-traffic\ncluster: demo\n---\nother: value\n```", "trailing YAML"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			markdown, err := renderer.doRender(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			body, live, err := renderLabFences(markdown)
			if err == nil || !strings.Contains(err.Error(), tc.want) || body != "" || live {
				t.Errorf("got body %q, live=%v, err=%v, want %q", body, live, err, tc.want)
			}
		})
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
		{"readiness view requires interactive comparison", "```k8s-cluster\nname: demo\nfixture: readiness-probe\n```\n```k8s-view\ncluster: demo\n```", "requires a k8s-readiness fence"},
		{"readiness action cannot start through read-only mirror", "```k8s-cluster\nname: demo\nfixture: readiness-probe\n```\n```k8s-view\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: request\n```", "requires a k8s-readiness fence"},
		{"repair selector with matching fixture", cluster + "```k8s-view\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: repair-selector\n```", "repair-selector requires the selector-mismatch fixture"},
		{"topology with readiness fixture", "```k8s-cluster\nname: demo\nfixture: readiness-probe\n```\n```k8s-topology\ncluster: demo\n```", "fixture \"readiness-probe\" is unsupported"},
		{"action-only cluster", cluster + "```k8s-action\ncluster: demo\noperation: request\n```", "has no start-capable"},
		{"definition-only cluster", cluster, "is not referenced by a k8s-view"},
		{"unknown field", cluster + "```k8s-view\ncluster: demo\nimage: test\n```", "field image not found"},
		{"unknown topology field", cluster + "```k8s-topology\ncluster: demo\nimage: test\n```", "field image not found"},
		{"unknown readiness cluster", "```k8s-readiness\nbaseline: a\nprobe: b\n```", "baseline and probe must reference readiness-probe clusters"},
		{"same readiness cluster", "```k8s-cluster\nname: demo\nfixture: readiness-probe\n```\n```k8s-readiness\nbaseline: demo\nprobe: demo\n```", "baseline and probe clusters must be independent"},
		{"conflicting readiness lanes", "```k8s-cluster\nname: healthy\nfixture: readiness-probe\n```\n```k8s-cluster\nname: incident\nfixture: readiness-probe\n```\n```k8s-readiness\nbaseline: healthy\nprobe: incident\n```\n```k8s-readiness\nbaseline: incident\nprobe: healthy\n```", `cluster "incident" is assigned to both probe and baseline readiness lanes`},
		{"wrong readiness fixture", cluster + strings.ReplaceAll(cluster, "demo", "other") + "```k8s-readiness\nbaseline: demo\nprobe: other\n```", "baseline and probe must reference readiness-probe clusters"},
		{"unknown readiness field", "```k8s-readiness\nbaseline: a\nprobe: b\nimage: test\n```", "field image not found"},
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

func TestKubernetesLab_ActionCanUseTopologyOrReadinessStart(t *testing.T) {
	inputs := map[string]string{
		"topology": "```k8s-topology\ncluster: demo\n```\n```k8s-action\ncluster: demo\noperation: request\n```\n" +
			"```k8s-cluster\nname: demo\nfixture: selector-match\n```",
		"readiness": "```k8s-cluster\nname: healthy\nfixture: readiness-probe\n```\n" +
			"```k8s-cluster\nname: incident\nfixture: readiness-probe\n```\n" +
			"```k8s-readiness\nbaseline: healthy\nprobe: incident\n```\n" +
			"```k8s-action\ncluster: incident\noperation: request\n```",
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			renderer := NewRenderMarkdownPlugin()
			markdown, err := renderer.doRender(input)
			if err != nil {
				t.Fatal(err)
			}
			body, live, err := renderLabFences(markdown)
			if err != nil || !live {
				t.Fatalf("render action with %s start-capable fence: live=%v err=%v body=%q", name, live, err, body)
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
