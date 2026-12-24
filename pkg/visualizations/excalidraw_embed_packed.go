//go:build markata_packedassets

package visualizations

import (
	_ "embed"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// Release builds embed the Excalidraw assets as a compressed archive written
// by internal/assetpack/cmd/assetpack. See excalidraw_embed.go for the plain
// embed.
//
//go:embed excalidraw.assetpack.zip
var excalidrawPack string

var excalidrawFiles = assetpack.New(excalidrawPack)
