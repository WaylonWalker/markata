//go:build js

package plugins

import (
	"errors"
	"fmt"

	"github.com/WaylonWalker/markata/pkg/models"
)

func newExcalidrawRenderer(config models.ExcalidrawConfig, darkMode bool) (excalidrawSVGRenderer, error) {
	switch config.Mode {
	case excalidrawModeAuto:
		return newAutoExcalidrawRenderer(darkMode)
	case excalidrawModeCached:
		return newCachedExcalidrawRenderer(config.Mode, darkMode)
	case excalidrawModeNative:
		return newNativeExcalidrawRenderer(darkMode)
	case excalidrawModeChromium:
		return nil, errors.New("excalidraw mode chromium requires the native Go build with Chrome or Chromium")
	default:
		return nil, fmt.Errorf("unsupported Excalidraw mode %q (supported: auto, cached, native, chromium)", config.Mode)
	}
}

func availableExcalidrawModes() []string {
	return []string{excalidrawModeAuto, excalidrawModeCached, excalidrawModeNative}
}
