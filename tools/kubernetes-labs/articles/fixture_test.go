package articles

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type resource struct {
	APIVersion string    `yaml:"apiVersion"`
	Kind       string    `yaml:"kind"`
	Metadata   metadata  `yaml:"metadata"`
	Spec       yaml.Node `yaml:"spec"`
}

type metadata struct {
	Name string `yaml:"name"`
}

func TestStaticArticlesUseCanonicalFixtureAndSafeTopology(t *testing.T) {
	// This test reads repository files only; it makes no network requests and
	// does not read kubeconfig or any cluster credentials.
	article, err := os.ReadFile("01-service-selectors.md")
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := os.ReadFile("../runtime.mjs")
	if err != nil {
		t.Fatal(err)
	}
	articleText := string(article)
	runtimeText := string(runtime)
	if !strings.Contains(articleText, "[canonical fixture](../runtime.mjs)") ||
		!strings.Contains(runtimeText, "export function fixture(") ||
		!strings.Contains(runtimeText, `labels: { app: "web" }`) ||
		!strings.Contains(runtimeText, `broken ? "missing" : "web"`) {
		t.Fatal("selector article must reference the canonical adapter fixture")
	}
	if strings.Contains(articleText, "```yaml") {
		t.Fatal("selector article must not duplicate the canonical fixture as YAML")
	}

	mapArticle, err := os.ReadFile("02-static-cluster-map.md")
	if err != nil {
		t.Fatal(err)
	}
	mapText := string(mapArticle)
	for _, want := range []string{
		"fixtures/online-boutique-topology.yaml",
		"Conceptual in-cluster caller",
		"frontend Service (ClusterIP)",
		"frontend Service",
		"selects app=frontend",
		"frontend ReplicaSet",
		"manages──▶ frontend Pods",
		"not a browser request",
		"no Ingress or LoadBalancer",
		"productcatalogservice Service",
		"selects app=productcatalogservice",
		"productcatalogservice ReplicaSet",
		"PRODUCT_CATALOG_SERVICE_ADDR=productcatalogservice:3550",
		"5b608cb1dfe317d05e4f1bb8c99b7618452fde87",
	} {
		if !strings.Contains(mapText, want) {
			t.Errorf("static map is missing %q", want)
		}
	}

	guide, err := os.ReadFile("04-guided-overview.md")
	if err != nil {
		t.Fatal(err)
	}
	guideText := string(guide)
	if !strings.Contains(guideText, "they do not include labels") ||
		strings.Contains(guideText, "Pod labels remain visible") {
		t.Fatal("guided overview must not claim labels appear in current snapshots")
	}

	fixture, err := os.ReadFile("fixtures/online-boutique-topology.yaml")
	if err != nil {
		t.Fatal(err)
	}
	fixtureText := string(fixture)
	if !strings.Contains(fixtureText, "DO NOT APPLY") ||
		!strings.Contains(fixtureText, "NOT RUNNABLE AS SHIPPED") {
		t.Fatal("static snapshot must carry its do-not-apply warning")
	}

	decoder := yaml.NewDecoder(strings.NewReader(fixtureText))
	seen := map[string]bool{}
	for {
		var item resource
		if err := decoder.Decode(&item); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("decode static manifest: %v", err)
		}
		key := item.Kind + "/" + item.Metadata.Name
		if seen[key] {
			t.Fatalf("duplicate resource %s", key)
		}
		seen[key] = true

		switch item.Kind {
		case "Deployment":
			var spec struct {
				Selector struct {
					MatchLabels map[string]string `yaml:"matchLabels"`
				} `yaml:"selector"`
				Template struct {
					Metadata struct {
						Labels map[string]string `yaml:"labels"`
					} `yaml:"metadata"`
					Spec struct {
						Containers []struct {
							Image string `yaml:"image"`
						} `yaml:"containers"`
					} `yaml:"spec"`
				} `yaml:"template"`
			}
			if err := item.Spec.Decode(&spec); err != nil {
				t.Fatalf("decode %s spec: %v", key, err)
			}
			wantLabel := map[string]string{"app": item.Metadata.Name}
			if !sameLabels(spec.Selector.MatchLabels, wantLabel) || !sameLabels(spec.Template.Metadata.Labels, wantLabel) {
				t.Errorf("%s selector and pod labels must match %v", key, wantLabel)
			}
			if len(spec.Template.Spec.Containers) != 1 || !strings.HasPrefix(spec.Template.Spec.Containers[0].Image, "example.invalid/") {
				t.Errorf("%s must use a non-routable placeholder image", key)
			}
		case "Service":
			var spec struct {
				Selector map[string]string `yaml:"selector"`
			}
			if err := item.Spec.Decode(&spec); err != nil {
				t.Fatalf("decode %s spec: %v", key, err)
			}
			if !sameLabels(spec.Selector, map[string]string{"app": item.Metadata.Name}) {
				t.Errorf("%s selector must match its Deployment pod labels", key)
			}
		default:
			t.Errorf("unexpected resource kind %q", item.Kind)
		}
	}

	for _, key := range []string{
		"Deployment/frontend", "Service/frontend",
		"Deployment/productcatalogservice", "Service/productcatalogservice",
	} {
		if !seen[key] {
			t.Errorf("static topology is missing %s", key)
		}
	}
}

func sameLabels(got, want map[string]string) bool {
	if len(got) != len(want) {
		return false
	}
	for key, value := range want {
		if got[key] != value {
			return false
		}
	}
	return true
}
