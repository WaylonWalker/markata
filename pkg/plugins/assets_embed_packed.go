//go:build markata_packedassets

package plugins

import (
	_ "embed"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// Release builds embed these asset trees as compressed archives written by
// internal/assetpack/cmd/assetpack. See assets_embed.go for the plain embeds.
var (
	//go:embed kubernetes_lab_assets.assetpack.zip
	labAssetsPack string
	labAssets     = assetpack.New(labAssetsPack)

	// Pinned lucide-static 1.48.0; see standalone_icons/LICENSE.
	//
	//go:embed standalone_icons.assetpack.zip
	standaloneIconsPack string
	standaloneIcons     = assetpack.New(standaloneIconsPack)
)
