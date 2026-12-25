//go:build !markata_packedassets

package workbench

import "embed"

// web holds only the assets the workbench serves. Node tests, browser test
// harnesses, READMEs and the unmounted offline proof-of-concept modules
// (offline-*.mjs) stay in the source tree for their own CI but are not
// embedded, so the router cannot serve them.
//
//go:embed web/*.js web/*.css web/index.html web/cms web/favicon.ico web/site-tree.LICENSE web/command-palette-example.md web/codemirror web/pierre-diffs web/wasm
var web embed.FS
