package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// TestTrees_ArchivesMatchSources rebuilds every tree from its sources and
// checks it against the plain embed file list. When an archive exists on disk
// (after running the packer), it must also be current, so a packed build can
// never ship stale assets from this checkout.
func TestTrees_ArchivesMatchSources(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list")
	}
	root, err := moduleRoot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	embeds, err := listEmbedFiles(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range trees {
		t.Run(tr.Package+"/"+tr.Prefix, func(t *testing.T) {
			want, err := buildArchive(root, tr, embeds)
			if err != nil {
				t.Fatal(err)
			}
			packed := assetpack.New(string(want))
			pkgDir := filepath.Join(root, filepath.FromSlash(tr.Package))
			count := 0
			for _, name := range embeds[tr.Package] {
				if !strings.HasPrefix(name, tr.Prefix+"/") {
					continue
				}
				count++
				src, err := os.ReadFile(filepath.Join(pkgDir, filepath.FromSlash(name)))
				if err != nil {
					t.Fatal(err)
				}
				got, err := packed.ReadFile(name)
				if err != nil {
					t.Fatalf("packed ReadFile(%q): %v", name, err)
				}
				if !bytes.Equal(got, src) {
					t.Fatalf("packed %q differs from source", name)
				}
			}
			if count == 0 {
				t.Fatal("tree has no embedded files")
			}

			onDisk, err := os.ReadFile(filepath.Join(pkgDir, tr.Archive))
			if errors.Is(err, fs.ErrNotExist) {
				return // plain builds do not need archives
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(onDisk, want) {
				t.Fatalf("%s is stale; run go run ./internal/assetpack/cmd/assetpack", tr.Archive)
			}
		})
	}
}
