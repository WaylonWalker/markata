//go:build !markata_packedassets

package workbench

import "embed"

//go:embed web
var web embed.FS
