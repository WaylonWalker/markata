//go:build js && wasm

package main

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

func TestRenderOptions_KubernetesLabs(t *testing.T) {
	source := "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n\n```k8s-view\ncluster: demo\n```\n"
	for _, mode := range []string{"off", "static", "interactive"} {
		options, err := parseRenderOptions([]byte(`{"kubernetes_labs":"` + mode + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		result, err := plugins.RenderStandalone(source, options)
		if err != nil {
			t.Fatal(err)
		}
		if result.Features["kubernetes_labs"] != (mode != "off") ||
			strings.Contains(result.BodyEndHTML, "./appearance/assets/kubernetes-lab/article.mjs") != (mode == "interactive") {
			t.Fatalf("mode %s not honored: %+v", mode, result)
		}
		for _, asset := range result.Assets {
			if strings.HasPrefix(asset.ID, "assets/kubernetes-lab/") && asset.Content != "" {
				t.Fatal("WASM bundled assets should remain linked")
			}
		}
	}
	for _, data := range []string{`{"kubernetes_labs":"bad"}`, `{"kubernetes_labs":""}`,
		`{"kubernetes_labs":true}`, `{"kubernetes_labs":null}`, `{"unknown":"off"}`, `[]`} {
		if _, err := parseRenderOptions([]byte(data)); err == nil {
			t.Fatalf("accepted invalid options %s", data)
		}
	}
	for _, data := range [][]byte{nil, []byte(`{}`)} {
		options, err := parseRenderOptions(data)
		if err != nil || options.KubernetesLabs != "off" {
			t.Fatalf("default changed: %+v, %v", options, err)
		}
	}
}
