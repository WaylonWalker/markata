//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

func parseRenderOptions(data []byte) (plugins.StandaloneOptions, error) {
	options := plugins.StandaloneOptions{AssetBase: "./appearance", OmitAssetContent: true, KubernetesLabs: "off"}
	if len(data) == 0 {
		return options, nil
	}
	var input struct {
		KubernetesLabs json.RawMessage `json:"kubernetes_labs"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return options, fmt.Errorf("invalid render options: %w", err)
	}
	if input.KubernetesLabs != nil {
		if err := json.Unmarshal(input.KubernetesLabs, &options.KubernetesLabs); err != nil {
			return options, fmt.Errorf("invalid kubernetes_labs option: %w", err)
		}
		if bytes.Equal(input.KubernetesLabs, []byte("null")) {
			return options, fmt.Errorf("kubernetes_labs must be off, static, or interactive")
		}
	}
	switch options.KubernetesLabs {
	case "off", "static", "interactive":
		return options, nil
	default:
		return options, fmt.Errorf("unsupported standalone Kubernetes labs mode %q", options.KubernetesLabs)
	}
}
