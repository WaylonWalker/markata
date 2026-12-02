//go:build !drawio_experimental || js

package plugins

import "github.com/WaylonWalker/markata/pkg/visualizations"

const drawioAvailable = false

func newDrawioEngine() visualizations.Renderer { return nil }
