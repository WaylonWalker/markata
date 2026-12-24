//go:build markata_packedassets

package servecontrol

import (
	_ "embed"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// Release builds embed the Pierre diff assets as a compressed archive written
// by internal/assetpack/cmd/assetpack. See web_pierre_embed.go for the plain
// embed.
//
//go:embed pierre-diffs.assetpack.zip
var pierreDiffPack string

var pierreDiffAssets = assetpack.New(pierreDiffPack)
