package plugins

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

const test3MFRootRels = `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rel0" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel" Target="/3D/3dmodel.model"/>%s</Relationships>`

func test3MFImage(t *testing.T, width, height int, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 51, G: 102, B: 204, A: 255})
		}
	}
	var buf bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&buf, img, nil)
	} else {
		err = png.Encode(&buf, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type test3MFEntry struct {
	name string
	data []byte
}

func test3MFZip(t *testing.T, entries ...test3MFEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, entry := range entries {
		file, err := writer.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func test3MFRels(thumbnailTarget string) []byte {
	extra := ""
	if thumbnailTarget != "" {
		extra = `<Relationship Id="rel1" Type="` + threeMFThumbnailRelType + `" Target="` + thumbnailTarget + `"/>`
	}
	return []byte(strings.Replace(test3MFRootRels, "%s", extra, 1))
}

func inspectTest3MF(t *testing.T, data []byte) (threeMFPackageInfo, error) {
	t.Helper()
	return inspect3MFPackage(bytes.NewReader(data), int64(len(data)))
}

func TestModelPreviewFormat_3MF(t *testing.T) {
	for _, tc := range []struct {
		filename string
		want     string
	}{
		{"part.3mf", "3mf"},
		{"PART.3MF", "3mf"},
		{"bambu-project.3mf", "3mf"},
		{"plate.gcode.3mf", ""},
		{"Plate.GCODE.3MF", ""},
		{"part.3mf.zip", ""},
		{"part.gcode", ""},
	} {
		if got := modelPreviewFormat(tc.filename); got != tc.want {
			t.Errorf("modelPreviewFormat(%q) = %q, want %q", tc.filename, got, tc.want)
		}
	}
}

func TestInspect3MFPackage_Thumbnails(t *testing.T) {
	pngData := test3MFImage(t, 4, 3, "png")
	jpegData := test3MFImage(t, 4, 3, "jpeg")
	model := []byte(`<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"/>`)
	for _, tc := range []struct {
		name    string
		entries []test3MFEntry
		want    []byte
		ext     string
		sliced  bool
	}{
		{"core default thumbnail", []test3MFEntry{
			{"_rels/.rels", test3MFRels("")}, {"3D/3dmodel.model", model}, {"Metadata/thumbnail.png", pngData},
		}, pngData, ".png", false},
		{"relationship thumbnail wins", []test3MFEntry{
			{"_rels/.rels", test3MFRels("/Metadata/cover.jpg")}, {"3D/3dmodel.model", model},
			{"Metadata/thumbnail.png", pngData}, {"Metadata/cover.jpg", jpegData},
		}, jpegData, ".jpg", false},
		{"bambu plate render", []test3MFEntry{
			{"_rels/.rels", test3MFRels("")}, {"3D/3dmodel.model", model},
			{"Metadata/plate_1.png", pngData}, {"Metadata/model_settings.config", []byte("<config/>")},
		}, pngData, ".png", false},
		{"case-insensitive part names", []test3MFEntry{
			{"_rels/.rels", test3MFRels("")}, {"3D/3dmodel.model", model}, {"metadata/Thumbnail.PNG", pngData},
		}, pngData, ".png", false},
		{"relationship to a missing part falls back", []test3MFEntry{
			{"_rels/.rels", test3MFRels("/Metadata/missing.png")}, {"Metadata/thumbnail.png", pngData},
		}, pngData, ".png", false},
		{"not an image", []test3MFEntry{
			{"_rels/.rels", test3MFRels("")}, {"Metadata/thumbnail.png", []byte("not a png")},
		}, nil, "", false},
		{"no thumbnail", []test3MFEntry{{"_rels/.rels", test3MFRels("")}, {"3D/3dmodel.model", model}}, nil, "", false},
		{"sliced print job", []test3MFEntry{
			{"_rels/.rels", test3MFRels("")}, {"3D/3dmodel.model", model},
			{"Metadata/plate_1.png", pngData}, {"Metadata/plate_1.gcode", []byte("G28\n")},
		}, pngData, ".png", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := inspectTest3MF(t, test3MFZip(t, tc.entries...))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Thumbnail, tc.want) || got.ThumbnailExt != tc.ext || got.Sliced != tc.sliced {
				t.Fatalf("got %d bytes %q sliced=%v, want %d bytes %q sliced=%v", len(got.Thumbnail), got.ThumbnailExt, got.Sliced, len(tc.want), tc.ext, tc.sliced)
			}
		})
	}
}

func TestInspect3MFPackage_RejectsMalformedAndUnsafeArchives(t *testing.T) {
	pngData := test3MFImage(t, 4, 3, "png")
	valid := test3MFZip(t, test3MFEntry{"_rels/.rels", test3MFRels("")}, test3MFEntry{"Metadata/thumbnail.png", pngData})
	truncated := valid[:len(valid)/2]
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"not a zip", []byte("solid part\nendsolid part\n")},
		{"truncated", truncated},
		{"parent traversal", test3MFZip(t, test3MFEntry{"../escape.png", pngData})},
		{"nested traversal", test3MFZip(t, test3MFEntry{"Metadata/../../escape.png", pngData})},
		{"absolute", test3MFZip(t, test3MFEntry{"/etc/passwd", pngData})},
		{"backslash", test3MFZip(t, test3MFEntry{`Metadata\thumbnail.png`, pngData})},
		{"drive letter", test3MFZip(t, test3MFEntry{"C:/thumbnail.png", pngData})},
		{"duplicate names", test3MFZip(t, test3MFEntry{"Metadata/thumbnail.png", pngData}, test3MFEntry{"metadata/THUMBNAIL.png", pngData})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := inspectTest3MF(t, tc.data); !errors.Is(err, ErrInvalid3MFPackage) {
				t.Fatalf("err = %v, want ErrInvalid3MFPackage", err)
			}
		})
	}
	if _, err := inspect3MFPackage(bytes.NewReader(valid), threeMFMaxArchiveBytes+1); !errors.Is(err, ErrInvalid3MFPackage) {
		t.Fatalf("oversized archive err = %v", err)
	}
}

func TestInspect3MFPackage_IgnoresUnusableThumbnails(t *testing.T) {
	// A corrupt CRC, an oversized declared size, and huge dimensions all leave
	// the package usable but without a poster.
	pngData := test3MFImage(t, 4, 3, "png")
	corrupt := test3MFZip(t, test3MFEntry{"Metadata/thumbnail.png", pngData})
	header := bytes.Index(corrupt, []byte("PK\x01\x02"))
	corrupt[header+16] ^= 0xff // central directory CRC-32
	huge := test3MFZip(t, test3MFEntry{"Metadata/thumbnail.png", test3MFImage(t, threeMFMaxThumbnailPixels+1, 1, "png")})
	var bomb bytes.Buffer
	writer := zip.NewWriter(&bomb)
	file, err := writer.Create("Metadata/thumbnail.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(append(pngData, make([]byte, threeMFMaxThumbnailBytes)...)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"corrupt CRC": corrupt, "huge dimensions": huge, "oversized": bomb.Bytes()} {
		t.Run(name, func(t *testing.T) {
			got, err := inspectTest3MF(t, data)
			if err != nil {
				t.Fatal(err)
			}
			if got.Thumbnail != nil {
				t.Fatalf("accepted unusable thumbnail (%d bytes)", len(got.Thumbnail))
			}
		})
	}
}

func TestLocalModelAssetName(t *testing.T) {
	for _, tc := range []struct {
		url, href, want string
		ok              bool
	}{
		{"/assets/models/part.3mf", "/post/", filepath.FromSlash("assets/models/part.3mf"), true},
		{"/assets/models/part%20one.3mf?rx=90", "/post/", filepath.FromSlash("assets/models/part one.3mf"), true},
		{"./part.3mf", "/blog/post/", filepath.FromSlash("blog/post/part.3mf"), true},
		{"part.3mf", "", "part.3mf", true},
		{"../../../../etc/part.3mf", "/a/", filepath.FromSlash("etc/part.3mf"), true},
		{"https://example.test/part.3mf", "/post/", "", false},
		{"//example.test/part.3mf", "/post/", "", false},
		{"/", "/post/", "", false},
	} {
		got, ok := localModelAssetName(tc.url, tc.href)
		if got != tc.want || ok != tc.ok {
			t.Errorf("localModelAssetName(%q, %q) = (%q, %v), want (%q, %v)", tc.url, tc.href, got, ok, tc.want, tc.ok)
		}
	}
}

func TestThreeMFPosterPath_IsContentAddressedAndSanitized(t *testing.T) {
	first := threeMFPosterPath("assets/models/My Part!.3mf", []byte("a"), ".png")
	if !strings.HasPrefix(first, "assets/model-posters/my-part.") || !strings.HasSuffix(first, ".png") {
		t.Fatalf("unexpected poster path %q", first)
	}
	if second := threeMFPosterPath("assets/models/My Part!.3mf", []byte("b"), ".png"); second == first {
		t.Fatalf("different thumbnails share %q", first)
	}
	if got := threeMFPosterPath("assets/models/...3mf", []byte("a"), ".jpg"); !strings.HasPrefix(got, "assets/model-posters/model.") {
		t.Fatalf("empty name not replaced: %q", got)
	}
}

func newTest3MFSite(t *testing.T, files map[string][]byte) (plugin *MDVideoPlugin, manager *lifecycle.Manager, outputDir string) {
	t.Helper()
	dir := t.TempDir()
	contentDir := filepath.Join(dir, "content")
	for name, data := range files {
		path := filepath.Join(contentDir, "static", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	outputDir = filepath.Join(dir, "output")
	manager = lifecycle.NewManager()
	manager.Config().ContentDir = contentDir
	manager.Config().OutputDir = outputDir
	plugin = NewMDVideoPlugin()
	if err := plugin.Configure(manager); err != nil {
		t.Fatal(err)
	}
	return plugin, manager, outputDir
}

func TestMDVideoPlugin_Local3MFUsesThumbnailPoster(t *testing.T) {
	pngData := test3MFImage(t, 4, 3, "png")
	part := test3MFZip(t, test3MFEntry{"_rels/.rels", test3MFRels("")}, test3MFEntry{"Metadata/thumbnail.png", pngData})
	plugin, manager, outputDir := newTest3MFSite(t, map[string][]byte{"assets/models/part.3mf": part, "posts/demo/bare.3mf": test3MFZip(t, test3MFEntry{"_rels/.rels", test3MFRels("")})})
	post := &models.Post{Href: "/posts/demo/", ArticleHTML: `<p><img src="/assets/models/part.3mf?rx=90" alt="Bracket"></p><p><img src="./bare.3mf" alt="Bare"></p><p><img src="/assets/models/missing.3mf" alt="Missing"></p>`}
	if err := plugin.processPost(post); err != nil {
		t.Fatal(err)
	}
	posterPath := threeMFPosterPath("assets/models/part.3mf", pngData, ".png")
	for _, want := range []string{
		`data-markata-model data-model-format="3mf" data-model-source="direct" data-model-url="/assets/models/part.3mf?rx=90"`,
		`<img src="/` + posterPath + `" alt="Bracket" width="768" height="576"`,
		`3D &middot; 3MF`,
		`>Download 3MF</a>`,
		`<noscript><a href="./bare.3mf">Open original 3D model</a></noscript>`,
		`data-model-url="/assets/models/missing.3mf"`,
	} {
		if !strings.Contains(post.ArticleHTML, want) {
			t.Errorf("missing %q in %s", want, post.ArticleHTML)
		}
	}
	if strings.Contains(post.ArticleHTML, "data-markata-stl-model") || strings.Count(post.ArticleHTML, "<img") != 1 {
		t.Errorf("3MF widgets must not use the STL marker or invent posters: %s", post.ArticleHTML)
	}
	if err := plugin.Write(manager); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(outputDir, filepath.FromSlash(posterPath)))
	if err != nil || !bytes.Equal(written, pngData) {
		t.Fatalf("poster not published: %v", err)
	}
	// A second write with identical bytes is a no-op.
	if err := plugin.Write(manager); err != nil {
		t.Fatal(err)
	}
}

func TestMDVideoPlugin_SlicedAndGCode3MFStayOrdinaryImages(t *testing.T) {
	sliced := test3MFZip(t, test3MFEntry{"_rels/.rels", test3MFRels("")}, test3MFEntry{"Metadata/plate_1.gcode", []byte("G28\n")})
	plugin, _, _ := newTest3MFSite(t, map[string][]byte{"assets/renamed.3mf": sliced})
	html := `<p><img src="/assets/plate.gcode.3mf" alt="Plate"></p><p><img src="/assets/renamed.3mf" alt="Renamed"></p><p><img src="https://dropper.waylonwalker.com/file/plate.gcode.3mf" alt="Remote"></p>`
	post := &models.Post{Href: "/post/", ArticleHTML: html}
	if err := plugin.processPost(post); err != nil {
		t.Fatal(err)
	}
	if post.ArticleHTML != html {
		t.Fatalf("sliced print jobs must not become mesh viewers: %s", post.ArticleHTML)
	}
}

func TestMDVideoPlugin_3MFPosterStaysInsideAssetRoot(t *testing.T) {
	pngData := test3MFImage(t, 4, 3, "png")
	outside := filepath.Join(t.TempDir(), "outside.3mf")
	if err := os.WriteFile(outside, test3MFZip(t, test3MFEntry{"Metadata/thumbnail.png", pngData}), 0o600); err != nil {
		t.Fatal(err)
	}
	plugin, _, _ := newTest3MFSite(t, map[string][]byte{"assets/keep.txt": []byte("x")})
	if err := os.Symlink(outside, filepath.Join(plugin.modelAssetsDir, "assets", "link.3mf")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	post := &models.Post{Href: "/post/", ArticleHTML: `<img src="/assets/link.3mf" alt="Link">`}
	if err := plugin.processPost(post); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(post.ArticleHTML, "<img") || len(plugin.modelPosters.snapshot()) != 0 {
		t.Fatalf("read a thumbnail through a symlink outside the asset root: %s", post.ArticleHTML)
	}
}

func TestDropper3MFUsesDropperPoster(t *testing.T) {
	got := replaceDropperSTLImages(`<img src="https://dropper.waylonwalker.com/file/project.3mf?token=secret" alt="Project">`)
	for _, want := range []string{
		`data-model-format="3mf" data-model-source="dropper"`,
		`src="https://dropper.waylonwalker.com/fmt/file/project.3mf.webp?height=576&amp;token=secret&amp;width=768"`,
		`3D &middot; 3MF`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestStandaloneModelAssets_3MFSelectsOnlyItsLoader(t *testing.T) {
	r, err := RenderStandalone("![Part](/assets/models/part.3mf)", StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"assets/vendor/three-r128/three.min.js",
		"assets/vendor/three-r128/OrbitControls.js",
		"assets/vendor/three-r128/BufferGeometryUtils.js",
		"assets/vendor/three-r128/markata-3mf-package.js",
		"assets/vendor/three-r128/3MFLoader.js",
	}
	if got := standaloneModelAssets(r.HTML); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("assets = %v, want %v", got, want)
	}
	if !r.Features["3mf_model"] || r.Features["stl_model"] {
		t.Fatalf("features = %v", r.Features)
	}
	both, err := RenderStandalone("![A](/a.stl)\n\n![B](/b.3mf)", StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := standaloneModelAssets(both.HTML); len(got) != 6 || got[3] != "assets/vendor/three-r128/STLLoader.js" {
		t.Fatalf("mixed assets = %v", got)
	}
	stl, err := RenderStandalone("![A](/a.stl)", StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range standaloneModelAssets(stl.HTML) {
		if strings.Contains(name, "3MF") || strings.Contains(name, "3mf") {
			t.Fatalf("STL page selected 3MF asset %s", name)
		}
	}
}

// zipWithCentralHeaders returns an archive of n minimal central directory
// headers and an end record that declares count entries and directorySize
// bytes ending at the record.
func zipWithCentralHeaders(n int, count uint16, directorySize uint32, zip64 bool) []byte {
	const header = 46
	data := make([]byte, 0, n*header+42)
	for i := 0; i < n; i++ {
		entry := make([]byte, header)
		binary.LittleEndian.PutUint32(entry, 0x02014b50)
		data = append(data, entry...)
	}
	if zip64 {
		locator := make([]byte, 20)
		binary.LittleEndian.PutUint32(locator, 0x07064b50)
		data = append(data, locator...)
	}
	end := make([]byte, 22)
	binary.LittleEndian.PutUint32(end, 0x06054b50)
	binary.LittleEndian.PutUint16(end[8:], count)
	binary.LittleEndian.PutUint16(end[10:], count)
	binary.LittleEndian.PutUint32(end[12:], directorySize)
	binary.LittleEndian.PutUint32(end[16:], uint32(len(data))-directorySize) //nolint:gosec // fixtures stay far below 4 GiB
	return append(data, end...)
}

func TestInspect3MFPackage_RejectsHeaderFloodsBeforeParsing(t *testing.T) {
	const flood = 50000 // 2.3 MB of minimal headers, built in memory
	for _, tc := range []struct {
		name string
		data []byte
	}{
		// An honest end record that declares too many entries.
		{"declared entries", zipWithCentralHeaders(threeMFMaxEntries+1, threeMFMaxEntries+1, (threeMFMaxEntries+1)*46, false)},
		// A lying end record: one small entry declared, thousands of headers
		// before it that archive/zip would otherwise parse.
		{"undeclared headers", func() []byte {
			data := zipWithCentralHeaders(flood, 1, 46, false)
			binary.LittleEndian.PutUint32(data[len(data)-6:], 0) // directory offset 0
			return data
		}()},
		{"oversized directory", zipWithCentralHeaders(1, 1, threeMFMaxDirectoryBytes+1, false)},
		{"zip64 count", zipWithCentralHeaders(1, 0xffff, 46, false)},
		{"zip64 locator", zipWithCentralHeaders(1, 1, 46, true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			_, err := inspectTest3MF(t, tc.data)
			runtime.ReadMemStats(&after)
			if !errors.Is(err, ErrInvalid3MFPackage) {
				t.Fatalf("err = %v, want ErrInvalid3MFPackage", err)
			}
			// Only the 64 KiB end-record tail may be read; no File structs.
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
				t.Fatalf("rejection allocated %d bytes", allocated)
			}
		})
	}
}
