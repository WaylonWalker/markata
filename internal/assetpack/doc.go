// Package assetpack stores embedded asset trees compressed inside the binary.
//
// Go's //go:embed directive stores file bytes uncompressed. Markata embeds
// tens of megabytes of browser JavaScript, CSS, SVG, and templates, which
// dominates release binary size. Release builds pack those trees into
// deflate-compressed zip archives and embed the archive instead.
//
// # Build Tag
//
// Packed embeds are opt-in with the markata_packedassets build tag. Without the
// tag every package embeds its asset tree directly, so `go build`, `go test`,
// and `go install` work from a clean checkout. Release builds run the packer
// first and then build with the tag:
//
//	go run ./internal/assetpack/cmd/assetpack
//	go build -tags markata_packedassets ./cmd/markata-go
//
// # Runtime Contract
//
// [FS] exposes the same method set as [embed.FS] (Open, ReadDir, ReadFile) and
// the same observable behavior: paths keep the embed directive prefix, files
// report mode 0444 and a zero modification time, directories report
// fs.ModeDir|0555, directory listings are sorted, and opened files implement
// io.Seeker and io.ReaderAt so net/http can serve them. Packed files decompress
// on first read and stay cached for the life of the process.
//
// # Archive Formats
//
// [Write] deflates each file separately, so reading one file decompresses only
// that file. [WriteSolid] gzips the whole archive as one stream, which suits
// trees of many small files; the first access inflates the entire tree.
// [New] detects the format from the leading bytes.
package assetpack
