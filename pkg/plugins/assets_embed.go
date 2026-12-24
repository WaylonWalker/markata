//go:build !markata_packedassets

package plugins

import "embed"

var (
	//go:embed kubernetes_lab_assets
	labAssets embed.FS

	// Pinned lucide-static 1.48.0; see standalone_icons/LICENSE.
	//
	//go:embed standalone_icons/*.svg standalone_icons/LICENSE
	standaloneIcons embed.FS
)
