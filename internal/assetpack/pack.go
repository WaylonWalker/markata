package assetpack

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"slices"
)

// Write packs the named files from fsys into a deterministic zip archive.
// Names are slash-separated paths valid for fs.ValidPath and are stored
// verbatim, so callers pass the exact paths the embed directive would use.
// Each file is deflated at maximum compression and stored uncompressed when
// deflate does not make it smaller (fonts, images, pre-compressed data).
// Entries are sorted and carry no timestamps, so identical inputs produce
// byte-identical archives.
func Write(w io.Writer, fsys fs.FS, names []string) error {
	return writeZip(w, fsys, names, true)
}

// WriteSolid packs the named files like [Write] but stores every entry
// uncompressed and gzips the whole archive as one stream. Trees made of many
// small files (icons, palettes, Markdown) compress far better this way, at the
// cost of decompressing the entire tree on first access.
func WriteSolid(w io.Writer, fsys fs.FS, names []string) error {
	gz, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	if err := writeZip(gz, fsys, names, false); err != nil {
		return err
	}
	return gz.Close()
}

func writeZip(w io.Writer, fsys fs.FS, names []string, deflate bool) error {
	sorted := slices.Clone(names)
	slices.Sort(sorted)
	zw := zip.NewWriter(w)
	var compressed bytes.Buffer
	fw, err := flate.NewWriter(&compressed, flate.BestCompression)
	if err != nil {
		return err
	}
	for i, name := range sorted {
		if i > 0 && sorted[i-1] == name {
			return fmt.Errorf("assetpack: duplicate path %q", name)
		}
		if !fs.ValidPath(name) || name == "." {
			return fmt.Errorf("assetpack: invalid path %q", name)
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		fh := &zip.FileHeader{
			Name:               name,
			Method:             zip.Store,
			CRC32:              crc32.ChecksumIEEE(data),
			CompressedSize64:   uint64(len(data)),
			UncompressedSize64: uint64(len(data)),
		}
		payload := data
		if deflate {
			compressed.Reset()
			fw.Reset(&compressed)
			if _, err := fw.Write(data); err != nil {
				return err
			}
			if err := fw.Close(); err != nil {
				return err
			}
			if compressed.Len() < len(data) {
				fh.Method = zip.Deflate
				fh.CompressedSize64 = uint64(compressed.Len()) //nolint:gosec // buffer lengths are never negative
				payload = compressed.Bytes()
			}
		}
		raw, err := zw.CreateRaw(fh)
		if err != nil {
			return err
		}
		if _, err := raw.Write(payload); err != nil {
			return err
		}
	}
	return zw.Close()
}
