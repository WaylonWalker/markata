//go:build markata_packedassets

package palettes

import (
	_ "embed"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// Release builds embed the built-in palettes as a compressed archive written
// by internal/assetpack/cmd/assetpack. See builtin_embed.go for the plain
// embed.
//
//go:embed palettes.assetpack.zip
var builtinPack string

var builtinFS = assetpack.New(builtinPack)
