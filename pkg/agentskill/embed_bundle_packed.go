//go:build markata_packedassets

package agentskill

import (
	_ "embed"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// Release builds embed the bundled skill as a compressed archive written by
// internal/assetpack/cmd/assetpack. See embed_bundle.go for the plain embed.
//
//go:embed markata-go-site.assetpack.zip
var bundledSkillsPack string

var bundledSkills = assetpack.New(bundledSkillsPack)
