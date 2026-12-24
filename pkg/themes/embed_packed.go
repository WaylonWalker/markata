//go:build !js && markata_packedassets

package themes

import (
	_ "embed"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// Release builds embed the default theme as a compressed archive written by
// internal/assetpack/cmd/assetpack. See embed_native.go for the plain embed.
//
//go:embed default.assetpack.zip
var defaultThemePack string

var defaultTheme = assetpack.New(defaultThemePack)
