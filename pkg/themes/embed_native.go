//go:build !js && !markata_packedassets

package themes

import "embed"

//go:embed all:default
var defaultTheme embed.FS
