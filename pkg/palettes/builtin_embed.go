//go:build !markata_packedassets

package palettes

import "embed"

//go:embed palettes/*.toml
var builtinFS embed.FS
