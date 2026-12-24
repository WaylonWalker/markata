// Command assetpack writes the compressed asset archives used by release
// builds tagged markata_packedassets.
//
// Run it from anywhere inside the module before a packed build:
//
//	go run ./internal/assetpack/cmd/assetpack          # write archives
//	go run ./internal/assetpack/cmd/assetpack -check   # verify archives are current
//
// The file list for each tree comes from `go list` EmbedFiles of an untagged
// build, so packed archives contain exactly the files the plain //go:embed
// directive would embed.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/WaylonWalker/markata/internal/assetpack"
)

// tree is one embedded asset tree that release builds pack.
type tree struct {
	// Package is the module-relative package directory.
	Package string
	// Prefix is the embed path prefix inside the package; every embedded file
	// under Prefix+"/" is packed with its full embed path.
	Prefix string
	// Archive is the archive file name written inside Package.
	Archive string
	// Solid gzips the whole archive as one stream instead of deflating each
	// file. Use it for trees of many small files.
	Solid bool
}

// trees lists every packed asset tree. Each entry needs a matching pair of
// build-tagged files in its package: one with the plain //go:embed directive
// (!markata_packedassets) and one embedding Archive (markata_packedassets).
var trees = []tree{
	{Package: "pkg/themes", Prefix: "default", Archive: "default.assetpack.zip"},
	{Package: "pkg/visualizations", Prefix: "excalidraw", Archive: "excalidraw.assetpack.zip"},
	{Package: "pkg/workbench", Prefix: "web", Archive: "web.assetpack.zip"},
	{Package: "pkg/servecontrol", Prefix: "pierre-diffs", Archive: "pierre-diffs.assetpack.zip"},
	{Package: "pkg/plugins", Prefix: "kubernetes_lab_assets", Archive: "kubernetes_lab_assets.assetpack.zip"},
	{Package: "pkg/plugins", Prefix: "standalone_icons", Archive: "standalone_icons.assetpack.zip", Solid: true},
	{Package: "pkg/agentskill", Prefix: "bundle/markata-go-site", Archive: "markata-go-site.assetpack.zip", Solid: true},
	{Package: "pkg/palettes", Prefix: "palettes", Archive: "palettes.assetpack.zip", Solid: true},
}

func main() {
	check := flag.Bool("check", false, "verify archives are current instead of writing them")
	flag.Parse()
	if err := run(context.Background(), *check, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "assetpack:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, check bool, out io.Writer) error {
	root, err := moduleRoot(ctx)
	if err != nil {
		return err
	}
	embeds, err := listEmbedFiles(ctx, root)
	if err != nil {
		return err
	}
	var stale []string
	for _, t := range trees {
		want, err := buildArchive(root, t, embeds)
		if err != nil {
			return err
		}
		dest := filepath.Join(root, filepath.FromSlash(t.Package), t.Archive)
		have, err := os.ReadFile(dest)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if bytes.Equal(have, want) {
			continue
		}
		rel := filepath.ToSlash(filepath.Join(t.Package, t.Archive))
		if check {
			stale = append(stale, rel)
			continue
		}
		if err := writeAtomic(dest, want); err != nil {
			return err
		}
		fmt.Fprintf(out, "wrote %s (%d bytes)\n", rel, len(want))
	}
	if len(stale) > 0 {
		return fmt.Errorf("stale or missing archives (run go run ./internal/assetpack/cmd/assetpack): %s", strings.Join(stale, ", "))
	}
	return nil
}

// buildArchive returns the deterministic archive bytes for one tree.
func buildArchive(root string, t tree, embeds map[string][]string) ([]byte, error) {
	files, ok := embeds[t.Package]
	if !ok {
		return nil, fmt.Errorf("package %s not found in go list output", t.Package)
	}
	prefix := t.Prefix + "/"
	var names []string
	for _, f := range files {
		if strings.HasPrefix(f, prefix) {
			names = append(names, f)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("package %s embeds no files under %s", t.Package, prefix)
	}
	var buf bytes.Buffer
	pkgFS := os.DirFS(filepath.Join(root, filepath.FromSlash(t.Package)))
	write := assetpack.Write
	if t.Solid {
		write = assetpack.WriteSolid
	}
	if err := write(&buf, pkgFS, names); err != nil {
		return nil, fmt.Errorf("pack %s/%s: %w", t.Package, t.Prefix, err)
	}
	return buf.Bytes(), nil
}

func moduleRoot(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "go", "env", "GOMOD").Output()
	if err != nil {
		return "", fmt.Errorf("go env GOMOD: %w", err)
	}
	gomod := strings.TrimSpace(string(out))
	if gomod == "" || gomod == os.DevNull {
		return "", errors.New("not inside a Go module")
	}
	return filepath.Dir(gomod), nil
}

// listEmbedFiles maps module-relative package dirs to their EmbedFiles for a
// native, untagged build. The explicit empty -tags overrides any GOFLAGS tag
// so the plain //go:embed directives are listed rather than the archives.
func listEmbedFiles(ctx context.Context, root string) (map[string][]string, error) {
	args := []string{"list", "-tags=", "-json=ImportPath,Dir,EmbedFiles"}
	seen := map[string]bool{}
	for _, t := range trees {
		if !seen[t.Package] {
			seen[t.Package] = true
			args = append(args, "./"+t.Package)
		}
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	result := map[string][]string{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg struct {
			Dir        string
			EmbedFiles []string
		}
		if err := dec.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode go list output: %w", err)
		}
		rel, err := filepath.Rel(root, pkg.Dir)
		if err != nil {
			return nil, err
		}
		result[filepath.ToSlash(rel)] = pkg.EmbedFiles
	}
	return result, nil
}

func writeAtomic(dest string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".assetpack-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}
