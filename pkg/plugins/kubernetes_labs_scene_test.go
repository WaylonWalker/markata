package plugins

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestKubernetesLab_SceneYAMLMatchesFixture(t *testing.T) {
	var fixtures map[string][2]any
	if err := json.Unmarshal(labFixtureJSON, &fixtures); err != nil {
		t.Fatal(err)
	}
	fixture, ok := fixtures[labReadinessPairFixture]
	if !ok {
		t.Fatal("generated fixture JSON has no readiness-pair fixture")
	}
	decode := func(source string) any {
		t.Helper()
		var value any
		if err := yaml.Unmarshal([]byte(source), &value); err != nil {
			t.Fatal(err)
		}
		// Normalize integers the same way as the JSON fixture.
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var normalized any
		if err := json.Unmarshal(data, &normalized); err != nil {
			t.Fatal(err)
		}
		return normalized
	}
	if got := decode(labSceneDeploymentYAML); !reflect.DeepEqual(got, fixture[0]) {
		t.Errorf("scene Deployment YAML differs from the adapter fixture:\n%v\n%v", got, fixture[0])
	}
	if got := decode(labSceneServiceYAML); !reflect.DeepEqual(got, fixture[1]) {
		t.Errorf("scene Service YAML differs from the adapter fixture:\n%v\n%v", got, fixture[1])
	}
	if fixtureValue(t, fixture[0], "spec", "replicas") != float64(2) {
		t.Error("readiness-pair fixture must run two replicas")
	}
	if fixtureValue(t, fixture[0], "spec", "template", "spec", "containers", 0, "readinessProbe", "initialDelaySeconds") != float64(3) {
		t.Error("readiness-pair fixture must delay its first probe by 3 seconds")
	}
	for moment, spec := range labSceneSpecs {
		full := decode(spec.full)
		if !reflect.DeepEqual(full, fixture[0]) && !reflect.DeepEqual(full, fixture[1]) {
			t.Errorf("%s full manifest is not an adapter fixture document", moment)
		}
		within := full
		if moment == labSceneProbe {
			// The probe excerpt is the container's readinessProbe block.
			within = fixtureValue(t, full, "spec", "template", "spec", "containers", 0)
		}
		if !fixtureSubset(decode(spec.excerpt), within) {
			t.Errorf("%s excerpt is not an exact excerpt of its manifest", moment)
		}
		if !strings.Contains(labSceneYAMLLines(spec.excerpt, spec.highlight), " data-hl>") {
			t.Errorf("%s excerpt highlights nothing", moment)
		}
	}
}

// fixtureSubset reports whether every key in part appears in full with the same value.
func fixtureSubset(part, full any) bool {
	switch value := part.(type) {
	case map[string]any:
		object, ok := full.(map[string]any)
		if !ok {
			return false
		}
		for key, item := range value {
			if !fixtureSubset(item, object[key]) {
				return false
			}
		}
		return true
	case []any:
		list, ok := full.([]any)
		if !ok || len(list) != len(value) {
			return false
		}
		for i := range value {
			if !fixtureSubset(value[i], list[i]) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(part, full)
	}
}

func TestKubernetesLab_ReadinessFixtureIsNotInlineAdmission(t *testing.T) {
	source := "```k8s-cluster\nname: demo\n---\n" + labSceneDeploymentYAML + "\n---\n" + labSceneServiceYAML + "\n```\n```k8s-scene\ncluster: demo\nmoment: traffic\n```"
	markdown, err := NewRenderMarkdownPlugin().doRender(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := renderLabFences(markdown); err == nil || !strings.Contains(err.Error(), "inline manifests differ") {
		t.Fatalf("inline readiness manifests must stay unsupported, got %v", err)
	}
}

func TestKubernetesLab_SceneArticle(t *testing.T) {
	input, err := os.ReadFile("../../tools/kubernetes-labs/article/pages/running-not-ready.md")
	if err != nil {
		t.Fatal(err)
	}

	markdown, err := NewRenderMarkdownPlugin().doRender(string(input))
	if err != nil {
		t.Fatal(err)
	}
	html, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render scene article: live=%v err=%v", live, err)
	}
	for _, moment := range []string{labSceneLifecycle, labSceneTraffic, labSceneProbe} {
		tag := `<markata-k8s-scene data-cluster="opening" data-fixture="readiness-pair" data-moment="` + moment + `">`
		if strings.Count(html, tag) != 1 {
			t.Errorf("want one %s scene", moment)
		}
	}
	if !strings.Contains(html, `<markata-k8s-scene data-cluster="opening" data-fixture="readiness-pair" data-moment="compare" data-baseline="steady">`) {
		t.Error("want one compare scene with the steady baseline")
	}
	for _, expected := range []string{
		"JavaScript is required to run this simulation.",
		"Simulated in your browser. Every step on this page comes from the engine.",
		"Recorded sequence, not a live cluster.",
		`<span class="k8s-scene__line" data-hl>          readinessProbe:</span>`,
		`<span class="k8s-scene__line" data-hl>  replicas: 2</span>`,
		`<span class="k8s-scene__line" data-hl>            initialDelaySeconds: 3</span>`,
		`<summary>Full manifest</summary>`,
		`data-pod-label="B" data-phase="Running" data-ready="false"`,
		`data-lane="probe" data-cluster="opening"`,
		`data-lane="baseline" data-cluster="steady"`,
		`data-kubelet>kubelet</span>`,
		`<span class="k8s-scene__line" data-hl>      nodePort: 31003</span>`,
		`data-operation="fail-readiness" aria-disabled="true">Fail Pod B's probe (right)`,
		`data-operation="traffic" aria-disabled="true"`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("scene article is missing %q", expected)
		}
	}
	for _, forbidden := range []string{"language-k8s-", "<script", "<button"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("unexpected %s in static scene output", forbidden)
		}
	}
}

func TestKubernetesLab_NodeLossArticle(t *testing.T) {
	input, err := os.ReadFile("../../tools/kubernetes-labs/article/pages/node-loss.md")
	if err != nil {
		t.Fatal(err)
	}
	markdown, err := NewRenderMarkdownPlugin().doRender(string(input))
	if err != nil {
		t.Fatal(err)
	}
	output, live, err := renderLabFences(markdown)
	if err != nil || !live {
		t.Fatalf("render node-loss article: live=%v err=%v", live, err)
	}
	for _, text := range []string{
		`data-moment="node-loss"`, `data-operation="lose-node-2"`,
		`data-operation="lose-node-3"`, `data-operation="restore-node"`,
		"Markata teaching eviction", "not native node-controller eviction",
		"new Pod UIDs", "remaining Nodes",
	} {
		if !strings.Contains(output, text) {
			t.Errorf("missing node-loss contract: %s", text)
		}
	}
	if strings.Contains(output, `data-operation="lose-node-1"`) {
		t.Error("control-plane node must not be a target")
	}
}

func TestKubernetesLab_SceneFenceAdmission(t *testing.T) {
	const pair = "```k8s-cluster\nname: demo\nfixture: readiness-pair\n```\n"
	const peer = "```k8s-cluster\nname: peer\nfixture: readiness-pair\n```\n"
	const single = "```k8s-cluster\nname: demo\nfixture: readiness-probe\n```\n"
	const selector = "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n"
	tests := []struct {
		name, source, wantError string
	}{
		{"lifecycle", pair + "```k8s-scene\ncluster: demo\nmoment: lifecycle\n```", ""},
		{"all moments share one cluster", pair + "```k8s-scene\ncluster: demo\nmoment: lifecycle\n```\n```k8s-scene\ncluster: demo\nmoment: traffic\n```\n```k8s-scene\ncluster: demo\nmoment: probe\ntitle: Custom <title>\n```", ""},
		{"compare", pair + peer + "```k8s-scene\ncluster: demo\nbaseline: peer\nmoment: compare\n```", ""},
		{"compare needs baseline", pair + "```k8s-scene\ncluster: demo\nmoment: compare\n```", "compare scene requires a baseline"},
		{"compare baseline must differ", pair + "```k8s-scene\ncluster: demo\nbaseline: demo\nmoment: compare\n```", "must be independent"},
		{"compare baseline must exist", pair + "```k8s-scene\ncluster: demo\nbaseline: peer\nmoment: compare\n```", `unknown cluster "peer"`},
		{"baseline only for compare", pair + peer + "```k8s-scene\ncluster: demo\nbaseline: peer\nmoment: probe\n```", "only the compare scene accepts a baseline"},
		{"unknown moment", pair + "```k8s-scene\ncluster: demo\nmoment: liveness\n```", "scene moment must be lifecycle, traffic, probe, compare, or node-loss"},
		{"unknown field", pair + "```k8s-scene\ncluster: demo\nmoment: probe\nreplicas: 2\n```", "field replicas not found"},
		{"single readiness fixture rejected", single + "```k8s-scene\ncluster: demo\nmoment: traffic\n```", "must use the readiness-pair fixture"},
		{"selector fixture rejected", selector + "```k8s-scene\ncluster: demo\nmoment: traffic\n```", "must use the readiness-pair fixture"},
		{"pair is scene-only", pair + "```k8s-scene\ncluster: demo\nmoment: probe\n```\n```k8s-view\ncluster: demo\n```", "readiness-pair clusters are available only to k8s-scene"},
		{"pair traffic transcript rejected", pair + "```k8s-scene\ncluster: demo\nmoment: probe\n```\n```k8s-traffic\ncluster: demo\n```", "readiness-pair clusters are available only to k8s-scene"},
		{"unknown cluster", selector + "```k8s-view\ncluster: demo\n```\n```k8s-scene\ncluster: other\nmoment: traffic\n```", `unknown cluster "other"`},
	}
	renderer := NewRenderMarkdownPlugin()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			markdown, err := renderer.doRender(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			html, _, err := renderLabFences(markdown)
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("unexpected rejection: %v", err)
				}
				if strings.Contains(html, "Custom <title>") {
					t.Error("scene title must be escaped")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("got %v, want %q", err, tc.wantError)
			}
		})
	}
}

// fixtureValue walks decoded JSON by map keys and slice indexes.
func fixtureValue(t *testing.T, value any, path ...any) any {
	t.Helper()
	for _, step := range path {
		switch key := step.(type) {
		case string:
			object, ok := value.(map[string]any)
			if !ok {
				t.Fatalf("fixture path %v: expected object at %q", path, key)
			}
			value = object[key]
		case int:
			list, ok := value.([]any)
			if !ok || key >= len(list) {
				t.Fatalf("fixture path %v: expected list index %d", path, key)
			}
			value = list[key]
		}
	}
	return value
}
