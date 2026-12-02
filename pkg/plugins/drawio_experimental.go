//go:build drawio_experimental && !js

package plugins

import "github.com/WaylonWalker/markata/pkg/visualizations"

const drawioAvailable = true

func newDrawioEngine() visualizations.Renderer { return visualizations.DrawioRenderer{} }
