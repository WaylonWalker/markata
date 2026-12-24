//go:build !markata_packedassets

package servecontrol

import "embed"

//go:embed pierre-diffs/*
var pierreDiffAssets embed.FS
