//go:build !markata_packedassets

package agentskill

import "embed"

//go:embed all:bundle/markata-go-site
var bundledSkills embed.FS
