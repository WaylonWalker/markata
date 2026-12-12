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
	fixture, ok := fixtures[labReadinessFixture]
	if !ok {
		t.Fatal("generated fixture JSON has no readiness-probe fixture")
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
	want := map[string]any{"readinessProbe": fixtureValue(t, fixture[0], "spec", "template", "spec", "containers", 0, "readinessProbe")}
	if got := decode(labSceneProbeYAML); !reflect.DeepEqual(got, want) {
		t.Errorf("scene probe YAML differs from the adapter fixture:\n%v\n%v", got, want)
	}
	lines := strings.Split(labSceneDeploymentYAML, "\n")
	spec := labSceneSpecs[labSceneLifecycle]
	if !spec.highlight(lines[17], 17) || strings.TrimSpace(lines[17]) != "readinessProbe:" || spec.highlight(lines[16], 16) {
		t.Error("lifecycle highlight must start at the readinessProbe block")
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
		tag := `<markata-k8s-scene data-cluster="opening" data-fixture="readiness-probe" data-moment="` + moment + `">`
		if strings.Count(html, tag) != 1 {
			t.Errorf("want one %s scene", moment)
		}
	}
	for _, expected := range []string{
		"JavaScript is required to run this simulation.",
		"Recorded sequence, not a live cluster.",
		`<span class="k8s-scene__line" data-hl>          readinessProbe:</span>`,
		`<span class="k8s-scene__line" data-hl>      nodePort: 31003</span>`,
		`data-operation="fail-readiness" aria-disabled="true"`,
		`data-operation="traffic" aria-disabled="true"`,
		"Simulated in your browser",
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

func TestKubernetesLab_SceneFenceAdmission(t *testing.T) {
	const readiness = "```k8s-cluster\nname: demo\nfixture: readiness-probe\n```\n"
	const selector = "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n"
	tests := []struct {
		name, source, wantError string
	}{
		{"lifecycle", readiness + "```k8s-scene\ncluster: demo\nmoment: lifecycle\n```", ""},
		{"all moments share one cluster", readiness + "```k8s-scene\ncluster: demo\nmoment: lifecycle\n```\n```k8s-scene\ncluster: demo\nmoment: traffic\n```\n```k8s-scene\ncluster: demo\nmoment: probe\ntitle: Custom <title>\n```", ""},
		{"read-only mirror of scene cluster", readiness + "```k8s-scene\ncluster: demo\nmoment: probe\n```\n```k8s-view\ncluster: demo\n```", ""},
		{"unknown moment", readiness + "```k8s-scene\ncluster: demo\nmoment: liveness\n```", "scene moment must be lifecycle, traffic, or probe"},
		{"unknown field", readiness + "```k8s-scene\ncluster: demo\nmoment: probe\nreplicas: 2\n```", "field replicas not found"},
		{"selector fixture rejected", selector + "```k8s-scene\ncluster: demo\nmoment: traffic\n```", `must use the readiness-probe fixture`},
		{"unknown cluster", readiness + "```k8s-view\ncluster: demo\n```\n```k8s-scene\ncluster: other\nmoment: traffic\n```", `unknown cluster "other"`},
		{"scene cluster cannot be a readiness lane", readiness + "```k8s-cluster\nname: peer\nfixture: readiness-probe\n```\n```k8s-scene\ncluster: demo\nmoment: probe\n```\n```k8s-readiness\nbaseline: peer\nprobe: demo\n```", "cannot also be a readiness lane"},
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
