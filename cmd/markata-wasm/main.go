//go:build js && wasm

// Command markata-wasm exposes the standalone renderer inside a browser worker.
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"
	"unicode/utf8"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

func main() {
	renderers := make(map[string]*plugins.StandaloneRenderer)
	render := js.FuncOf(func(_ js.Value, args []js.Value) (response any) {
		defer func() {
			if value := recover(); value != nil {
				response = errorJSON(fmt.Sprintf("render failed: %v", value))
			}
		}()
		if len(args) < 1 || len(args) > 2 || args[0].Type() != js.TypeString {
			return errorJSON("Pass a Markdown string and optional render options object")
		}
		var optionData []byte
		if len(args) == 2 {
			if args[1].Type() != js.TypeObject || args[1].IsNull() || js.Global().Get("Array").Call("isArray", args[1]).Bool() {
				return errorJSON("Render options must be an object")
			}
			optionData = []byte(js.Global().Get("JSON").Call("stringify", args[1]).String())
		}
		options, err := parseRenderOptions(optionData)
		if err != nil {
			return errorJSON(err.Error())
		}
		renderer := renderers[options.KubernetesLabs]
		if renderer == nil {
			renderer = plugins.NewStandaloneRenderer(options)
			renderers[options.KubernetesLabs] = renderer
		}
		source := args[0].String()
		if len(source) > 200000 || !utf8.ValidString(source) {
			return errorJSON("Markdown must contain at most 200,000 UTF-8 bytes")
		}
		result, err := renderer.Render(source)
		if err != nil {
			return errorJSON(err.Error())
		}
		// Bundled dependencies are served once as static files. Only generated code
		// travels with each render, never the multi-megabyte Mermaid bundle.
		for i := range result.Assets {
			asset := &result.Assets[i]
			if asset.ID != "css/chroma.css" && len(asset.ID) >= 10 && asset.ID[:10] == "generated-" {
				continue
			}
			asset.Content = ""
		}
		// Source-line mapping uses the same parser as the native renderer.
		// The standalone demo ignores this additive field; the hosted editor
		// needs it for source/preview scrolling before enabling a WASM path.
		payload := struct {
			*plugins.StandaloneResult
			SourceLines []int `json:"source_lines"`
		}{StandaloneResult: result, SourceLines: renderer.SourceLines(source)}
		data, err := json.Marshal(payload)
		if err != nil {
			return errorJSON(err.Error())
		}
		return string(data)
	})
	js.Global().Set("markataRender", render)
	select {}
}

func errorJSON(message string) string {
	data, _ := json.Marshal(map[string]string{"error": message})
	return string(data)
}
