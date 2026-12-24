package plugins

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // Register JPEG for 3MF thumbnail validation.
	_ "image/png"  // Register PNG for 3MF thumbnail validation.
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/logging"
	"github.com/WaylonWalker/markata/pkg/models"
)

var mdVideoLog = logging.Component("md_video").Phase("render")

// 3MF package limits. They match the browser package reader
// (markata-3mf-package.js), so a model never gets a poster the viewer refuses
// to open. The build only indexes the archive and reads one small thumbnail
// part into memory; it never extracts entries to the filesystem.
const (
	threeMFMaxArchiveBytes     = 128 << 20
	threeMFMaxEntries          = 4096
	threeMFMaxDirectoryBytes   = 4 << 20
	threeMFMaxRelsBytes        = 256 << 10
	threeMFMaxThumbnailBytes   = 8 << 20
	threeMFMaxThumbnailPixels  = 4096
	threeMFThumbnailRelType    = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail"
	threeMFPosterOutputDir     = "assets/model-posters"
	threeMFPosterHashLength    = 16
	threeMFPosterMaxNameLength = 48
)

// ErrInvalid3MFPackage reports a 3MF archive the build refuses to inspect.
var ErrInvalid3MFPackage = errors.New("invalid 3MF package")

// threeMFGCodeEntryRegex matches the plate G-code a slicer embeds in a
// sliced project (.gcode.3mf). Such packages are print jobs, not meshes.
var threeMFGCodeEntryRegex = regexp.MustCompile(`(?i)^metadata/plate_\d+\.gcode$`)

var threeMFPosterNameRegex = regexp.MustCompile(`[^a-z0-9_-]+`)

// threeMFPackageInfo is what the build learns from a local 3MF archive.
type threeMFPackageInfo struct {
	// Thumbnail holds validated PNG or JPEG bytes, or nil when none is usable.
	Thumbnail []byte
	// ThumbnailExt is ".png" or ".jpg" when Thumbnail is set.
	ThumbnailExt string
	// Sliced is true when the package contains plate G-code.
	Sliced bool
}

// isSliced3MFName reports whether a file name is a sliced 3MF print job.
func isSliced3MFName(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".gcode.3mf")
}

// inspect3MFFile opens a regular local 3MF file inside root and inspects it.
// root confines symlink resolution, so a package cannot be read from outside
// the published asset directory.
func inspect3MFFile(root *os.Root, name string) (threeMFPackageInfo, error) {
	file, err := root.Open(name)
	if err != nil {
		return threeMFPackageInfo{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return threeMFPackageInfo{}, err
	}
	if !info.Mode().IsRegular() {
		return threeMFPackageInfo{}, fmt.Errorf("%w: %s is not a regular file", ErrInvalid3MFPackage, name)
	}
	return inspect3MFPackage(file, info.Size())
}

// inspect3MFPackage reads the archive directory and, at most, the package
// relationships and one thumbnail part. It rejects oversized, ambiguous, and
// unsafe archives instead of guessing.
func inspect3MFPackage(reader io.ReaderAt, size int64) (threeMFPackageInfo, error) {
	var result threeMFPackageInfo
	if size <= 0 || size > threeMFMaxArchiveBytes {
		return result, fmt.Errorf("%w: archive size %d outside 1..%d bytes", ErrInvalid3MFPackage, size, threeMFMaxArchiveBytes)
	}
	// archive/zip parses every central directory header it finds before any
	// count check, so bound the directory from the end record first.
	if err := check3MFDirectory(reader, size); err != nil {
		return result, err
	}
	archive, err := zip.NewReader(reader, size)
	if err != nil {
		return result, fmt.Errorf("%w: %w", ErrInvalid3MFPackage, err)
	}
	if len(archive.File) == 0 || len(archive.File) > threeMFMaxEntries {
		return result, fmt.Errorf("%w: %d entries outside 1..%d", ErrInvalid3MFPackage, len(archive.File), threeMFMaxEntries)
	}
	entries := make(map[string]*zip.File, len(archive.File))
	for _, file := range archive.File {
		name, ok := safe3MFPartName(file.Name)
		if !ok {
			return result, fmt.Errorf("%w: unsafe entry name %q", ErrInvalid3MFPackage, file.Name)
		}
		key := strings.ToLower(name)
		if _, exists := entries[key]; exists {
			// OPC part names are case-insensitive and unique.
			return result, fmt.Errorf("%w: duplicate entry %q", ErrInvalid3MFPackage, file.Name)
		}
		entries[key] = file
		if threeMFGCodeEntryRegex.MatchString(name) {
			result.Sliced = true
		}
	}
	for _, candidate := range threeMFThumbnailCandidates(entries) {
		file := entries[strings.ToLower(candidate)]
		if file == nil {
			continue
		}
		data, ext, err := read3MFThumbnail(file)
		if err != nil {
			continue
		}
		result.Thumbnail, result.ThumbnailExt = data, ext
		break
	}
	return result, nil
}

const (
	zipEndSignature       = 0x06054b50
	zipEndLength          = 22
	zipMaxCommentLength   = 0xffff
	zip64LocatorSignature = 0x07064b50
	zip64LocatorLength    = 20
)

// check3MFDirectory reads the end of central directory record and rejects
// archives whose declared entry count or directory size exceeds the limits,
// or whose directory does not end exactly at the end record. That last rule
// stops archive/zip from scanning undeclared headers: its directory reader
// runs from the declared offset to the end of the file. ZIP64 (and its
// locator) is rejected, like multi-disk archives; no valid 3MF within these
// limits needs it, and the browser reader rejects it too.
func check3MFDirectory(reader io.ReaderAt, size int64) error {
	record, endOffset, zip64Locator, err := readZipEndRecord(reader, size)
	if err != nil {
		return err
	}
	disk, directoryDisk := binary.LittleEndian.Uint16(record[4:]), binary.LittleEndian.Uint16(record[6:])
	diskEntries, entries := binary.LittleEndian.Uint16(record[8:]), binary.LittleEndian.Uint16(record[10:])
	directorySize, directoryOffset := binary.LittleEndian.Uint32(record[12:]), binary.LittleEndian.Uint32(record[16:])
	switch {
	case zip64Locator || entries == 0xffff || directorySize == 0xffffffff || directoryOffset == 0xffffffff:
		return fmt.Errorf("%w: ZIP64 archives are not supported", ErrInvalid3MFPackage)
	case disk != 0 || directoryDisk != 0 || diskEntries != entries:
		return fmt.Errorf("%w: multi-disk archives are not supported", ErrInvalid3MFPackage)
	case entries == 0 || int(entries) > threeMFMaxEntries:
		return fmt.Errorf("%w: %d entries outside 1..%d", ErrInvalid3MFPackage, entries, threeMFMaxEntries)
	case directorySize > threeMFMaxDirectoryBytes || int64(directorySize) < int64(entries)*46:
		return fmt.Errorf("%w: central directory size %d invalid for %d entries", ErrInvalid3MFPackage, directorySize, entries)
	case int64(directoryOffset)+int64(directorySize) != endOffset:
		return fmt.Errorf("%w: central directory does not end at the end record", ErrInvalid3MFPackage)
	}
	return nil
}

// readZipEndRecord returns the end of central directory record, its archive
// offset, and whether a ZIP64 locator precedes it. It reads at most the
// 64 KiB tail that can hold the record and its comment.
func readZipEndRecord(reader io.ReaderAt, size int64) (record []byte, offset int64, zip64Locator bool, err error) {
	tailLength := min(size, int64(zipEndLength+zipMaxCommentLength))
	if tailLength < zipEndLength {
		return nil, 0, false, fmt.Errorf("%w: archive too small", ErrInvalid3MFPackage)
	}
	tail := make([]byte, tailLength)
	if _, err := reader.ReadAt(tail, size-tailLength); err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, false, fmt.Errorf("%w: read end record: %w", ErrInvalid3MFPackage, err)
	}
	for i := len(tail) - zipEndLength; i >= 0; i-- {
		if binary.LittleEndian.Uint32(tail[i:]) == zipEndSignature &&
			i+zipEndLength+int(binary.LittleEndian.Uint16(tail[i+20:])) == len(tail) {
			locator := i >= zip64LocatorLength && binary.LittleEndian.Uint32(tail[i-zip64LocatorLength:]) == zip64LocatorSignature
			return tail[i : i+zipEndLength], size - tailLength + int64(i), locator, nil
		}
	}
	return nil, 0, false, fmt.Errorf("%w: missing end of central directory", ErrInvalid3MFPackage)
}

// safe3MFPartName normalizes a ZIP entry name to an OPC part name and
// rejects names that could escape a directory if anything ever wrote them.
func safe3MFPartName(name string) (string, bool) {
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" || strings.ContainsAny(trimmed, "\\\x00:") || strings.HasPrefix(trimmed, "/") {
		return "", false
	}
	for _, part := range strings.Split(trimmed, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return trimmed, true
}

// threeMFThumbnailCandidates lists thumbnail part names in preference order:
// the package thumbnail relationship, the core default, then Bambu Studio
// and OrcaSlicer's first plate render.
func threeMFThumbnailCandidates(entries map[string]*zip.File) []string {
	candidates := []string{}
	if rels := entries["_rels/.rels"]; rels != nil {
		candidates = append(candidates, threeMFRelationshipThumbnails(rels)...)
	}
	return append(candidates, "Metadata/thumbnail.png", "Metadata/plate_1.png")
}

func threeMFRelationshipThumbnails(file *zip.File) []string {
	if file.UncompressedSize64 > threeMFMaxRelsBytes {
		return nil
	}
	data, err := readZipEntry(file, threeMFMaxRelsBytes)
	if err != nil {
		return nil
	}
	var rels struct {
		Relationships []struct {
			Target string `xml:"Target,attr"`
			Type   string `xml:"Type,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(data, &rels); err != nil {
		return nil
	}
	targets := []string{}
	for _, rel := range rels.Relationships {
		if rel.Type != threeMFThumbnailRelType {
			continue
		}
		// Package-root relationship targets resolve against the package root.
		target := strings.TrimPrefix(path.Clean("/"+rel.Target), "/")
		if name, ok := safe3MFPartName(target); ok {
			targets = append(targets, name)
		}
	}
	return targets
}

// read3MFThumbnail returns validated image bytes and the matching extension.
func read3MFThumbnail(file *zip.File) (data []byte, ext string, err error) {
	if file.UncompressedSize64 > threeMFMaxThumbnailBytes {
		return nil, "", fmt.Errorf("%w: thumbnail exceeds %d bytes", ErrInvalid3MFPackage, threeMFMaxThumbnailBytes)
	}
	data, err = readZipEntry(file, threeMFMaxThumbnailBytes)
	if err != nil {
		return nil, "", err
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("%w: thumbnail: %w", ErrInvalid3MFPackage, err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > threeMFMaxThumbnailPixels || config.Height > threeMFMaxThumbnailPixels {
		return nil, "", fmt.Errorf("%w: thumbnail is %dx%d", ErrInvalid3MFPackage, config.Width, config.Height)
	}
	switch format {
	case "png":
		return data, extPNG, nil
	case "jpeg":
		return data, extJPG, nil
	default:
		return nil, "", fmt.Errorf("%w: unsupported thumbnail format %q", ErrInvalid3MFPackage, format)
	}
}

// readZipEntry reads at most limit bytes. archive/zip verifies the CRC when
// the entry is read to its end, so truncated or corrupt data is an error.
func readZipEntry(file *zip.File, limit int64) ([]byte, error) {
	if file.Flags&0x1 != 0 {
		return nil, fmt.Errorf("%w: encrypted entry %q", ErrInvalid3MFPackage, file.Name)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: entry %q exceeds %d bytes", ErrInvalid3MFPackage, file.Name, limit)
	}
	return data, nil
}

// threeMFPosterPath returns the output-relative, content-addressed path for a
// model thumbnail. The name comes from the model URL, never from ZIP entries.
func threeMFPosterPath(modelPath string, thumbnail []byte, ext string) string {
	base := strings.ToLower(path.Base(modelPath))
	base = strings.TrimSuffix(base, path.Ext(base))
	base = strings.Trim(threeMFPosterNameRegex.ReplaceAllString(base, "-"), "-")
	if len(base) > threeMFPosterMaxNameLength {
		base = strings.Trim(base[:threeMFPosterMaxNameLength], "-")
	}
	if base == "" {
		base = "model"
	}
	sum := sha256.Sum256(thumbnail)
	return threeMFPosterOutputDir + "/" + base + "." + hex.EncodeToString(sum[:])[:threeMFPosterHashLength] + ext
}

// localModelAssetName maps a root-relative or page-relative model URL to a
// local name inside the published asset directory. Absolute URLs are never
// read at build time.
func localModelAssetName(modelURL, pageHref string) (string, bool) {
	parsed, err := url.Parse(modelURL)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Opaque != "" {
		return "", false
	}
	resolved := parsed.Path
	if !strings.HasPrefix(resolved, "/") {
		// Relative URLs resolve against the published page URL.
		base := "/"
		if trimmed := strings.Trim(pageHref, "/"); trimmed != "" {
			base = "/" + trimmed + "/"
		}
		baseURL, err := url.Parse(base)
		if err != nil {
			return "", false
		}
		resolved = baseURL.ResolveReference(&url.URL{Path: parsed.Path}).Path
	}
	clean := path.Clean("/" + resolved)
	name := filepath.FromSlash(strings.TrimPrefix(clean, "/"))
	if name == "" || name == "." || !filepath.IsLocal(name) {
		return "", false
	}
	return name, true
}

// threeMFPosterSet collects build-time posters during Render for Write.
type threeMFPosterSet struct {
	mu       sync.Mutex
	posters  map[string][]byte
	packages map[string]threeMFPackageInfo
}

func (s *threeMFPosterSet) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.posters = nil
	s.packages = nil
}

func (s *threeMFPosterSet) add(outputPath string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.posters == nil {
		s.posters = map[string][]byte{}
	}
	s.posters[outputPath] = data
}

func (s *threeMFPosterSet) snapshot() map[string][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make(map[string][]byte, len(s.posters))
	for name, data := range s.posters {
		result[name] = data
	}
	return result
}

// inspect memoizes package inspection by local name, size, and modification
// time, so a model shared by many posts is opened once per build.
func (s *threeMFPosterSet) inspect(root *os.Root, name string) (threeMFPackageInfo, error) {
	info, err := root.Stat(name)
	if err != nil {
		return threeMFPackageInfo{}, err
	}
	key := name + "\x00" + strconv.FormatInt(info.Size(), 10) + "\x00" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
	s.mu.Lock()
	cached, ok := s.packages[key]
	s.mu.Unlock()
	if ok {
		return cached, nil
	}
	result, err := inspect3MFFile(root, name)
	if err != nil {
		return threeMFPackageInfo{}, err
	}
	s.mu.Lock()
	if s.packages == nil {
		s.packages = map[string]threeMFPackageInfo{}
	}
	s.packages[key] = result
	s.mu.Unlock()
	return result, nil
}

// localModelResolver returns the build-time inspector for a post's direct
// model URLs. Only local 3MF files under the published asset directory are
// read. A sliced package (plate G-code) is left as an ordinary image.
func (p *MDVideoPlugin) localModelResolver(post *models.Post) func(modelURL, format string) (string, bool) {
	if p.modelAssetsDir == "" {
		return nil
	}
	pageHref := ""
	if post != nil {
		pageHref = post.Href
	}
	return func(modelURL, format string) (string, bool) {
		if format != modelFormat3MF {
			return "", false
		}
		name, ok := localModelAssetName(modelURL, pageHref)
		if !ok {
			return "", false
		}
		root, err := os.OpenRoot(p.modelAssetsDir)
		if err != nil {
			return "", false
		}
		defer root.Close()
		result, err := p.modelPosters.inspect(root, name)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				mdVideoLog.Warnf("3MF poster skipped for %s: %v", modelURL, err)
			}
			return "", false
		}
		if result.Sliced {
			return "", true
		}
		if len(result.Thumbnail) == 0 {
			return "", false
		}
		outputPath := threeMFPosterPath(filepath.ToSlash(name), result.Thumbnail, result.ThumbnailExt)
		p.modelPosters.add(outputPath, result.Thumbnail)
		return "/" + outputPath, false
	}
}

// Write publishes collected 3MF posters as content-addressed static assets
// inside the output root.
func (p *MDVideoPlugin) Write(m *lifecycle.Manager) error {
	posters := p.modelPosters.snapshot()
	if len(posters) == 0 {
		return nil
	}
	outputDir := m.Config().OutputDir
	outputFS, err := openOutputRoot(outputDir)
	if err != nil {
		return fmt.Errorf("open model poster output: %w", err)
	}
	defer outputFS.Close()
	names := make([]string, 0, len(posters))
	for name := range posters {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		target := filepath.Join(outputDir, filepath.FromSlash(name))
		if err := validateOutputPath(outputDir, target); err != nil {
			return err
		}
		// Content-addressed names mean identical bytes need no rewrite.
		if existing, err := outputFS.ReadFile(filepath.FromSlash(name)); err == nil && bytes.Equal(existing, posters[name]) {
			continue
		}
		if err := writeOutputFileAtomic(outputFS, outputDir, target, posters[name]); err != nil {
			return fmt.Errorf("write model poster %s: %w", name, err)
		}
	}
	return nil
}
