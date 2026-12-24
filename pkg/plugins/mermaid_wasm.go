//go:build js && wasm

package plugins

import (
	"fmt"
	"log"

	"github.com/WaylonWalker/markata/pkg/models"
)

func availableMermaidModes() []string {
	return []string{mermaidModeClient}
}

func newMermaidRenderer(config models.MermaidConfig, _ *mermaidPaletteColors) (mermaidRenderer, error) {
	if config.Mode != "client" {
		return nil, fmt.Errorf("WASM supports client Mermaid rendering only")
	}
	return &clientRenderer{config: config}, nil
}

func bundledMermaidJSSupports(string) bool { return true }

// The WASM build has no native renderer, so no native error falls back.
func nativeMermaidFallsBackToClient(error) bool { return false }

func warnMermaidUnrenderable(postPath, _ string, err error) {
	log.Printf("[mermaid] warning: %s: diagram is published as a code block: %v", postPath, err)
}

func warnNativeMermaidFallback(postPath, _ string, err error) {
	log.Printf("[mermaid] warning: %s: diagram falls back to client-side Mermaid: %v", postPath, err)
}
