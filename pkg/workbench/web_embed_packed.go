//go:build markata_packedassets

package workbench

import (
	_ "embed"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// Release builds embed the workbench web assets as a compressed archive
// written by internal/assetpack/cmd/assetpack. See web_embed.go for the plain
// embed.
//
//go:embed web.assetpack.zip
var webPack string

var web = assetpack.New(webPack)
