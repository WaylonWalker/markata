package pageweight

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// The regular expressions below are the original page-weight implementation.
// They stay in the tests as the reference for the byte scanners.
var (
	refScriptPattern = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	refStylePattern  = regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style\s*>`)
	refLinkPattern   = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	refImagePattern  = regexp.MustCompile(`(?i)<img\b`)
	refIframePattern = regexp.MustCompile(`(?i)<iframe\b`)
	refGraphPattern  = regexp.MustCompile(`(?is)\bdata-graph="([^"]*)"`)
	refSrcPattern    = regexp.MustCompile(`(?i)(?:^|\s)src\s*=`)
)

// analyzeWithRegexp is the pre-scanner Analyze, kept verbatim as the oracle.
func analyzeWithRegexp(path string, html []byte, limits Limits) Page {
	p := Page{
		Path:      filepath.ToSlash(path),
		Kind:      "page",
		HTMLBytes: len(html),
		Findings:  []Finding{},
	}
	if bytes.Contains(html, []byte(`class="post h-entry`)) {
		p.Kind = pageKindPost
	} else if bytes.Contains(html, []byte(`feed h-feed`)) {
		p.Kind = "feed"
	}
	for _, match := range refScriptPattern.FindAllSubmatch(html, -1) {
		attrs := strings.ToLower(string(match[1]))
		size := len(match[2])
		if refSrcPattern.MatchString(attrs) {
			p.ExternalScripts++
			continue
		}
		if strings.Contains(attrs, "application/json") || strings.Contains(attrs, "ld+json") {
			p.EmbeddedJSONBytes += size
			if strings.Contains(attrs, "post-copy__payload") {
				p.PostCopyJSONBytes += size
			}
			if strings.Contains(attrs, "feed-sidebar-data") {
				p.SidebarJSONBytes += size
			}
		} else {
			p.InlineJSBytes += size
		}
	}
	for _, match := range refStylePattern.FindAllSubmatch(html, -1) {
		p.InlineCSSBytes += len(match[1])
	}
	for _, match := range refLinkPattern.FindAll(html, -1) {
		if bytes.Contains(bytes.ToLower(match), []byte("stylesheet")) {
			p.StylesheetLinks++
		}
	}
	for _, match := range refGraphPattern.FindAllSubmatch(html, -1) {
		p.GraphAttributeBytes += len(match[1])
	}
	p.ImageElements = len(refImagePattern.FindAllIndex(html, -1))
	p.IframeElements = len(refIframePattern.FindAllIndex(html, -1))

	addFindings(&p, limits)
	return p
}

func assertScannerMatchesRegexp(t *testing.T, name string, html []byte) {
	t.Helper()
	limits := DefaultLimits()
	got := Analyze(name, html, limits)
	want := analyzeWithRegexp(name, html, limits)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: scanner differs from regexp\n got: %+v\nwant: %+v", name, got, want)
	}
}

var scannerEdgeCases = []string{
	``,
	`<script>`,
	`<script>a</script>`,
	`<SCRIPT type="Application/JSON">{"a":1}</SCRIPT >`,
	`<script id="feed-sidebar-data" type="application/json">[1,2]</script>`,
	`<script class="post-copy__payload" type="application/ld+json">{}</script>`,
	`<script src="/a.js"></script><script SRC = "/b.js"></script><script data-src="x">x</script>`,
	`<script	src="/a.js"></script><script\nsrc="/a.js"></script><script` + "\f" + `src=x></script>`,
	`<scripts>x</script><script>y</scripts></script>`,
	`<script>a</script\n\t >b</script>`,
	`<script>a</ script>b</script>`,
	`<script a="1>2">body</script>`,
	`<script>never closed <style>x</style>`,
	`<script attrs never closed`,
	`<script>one</script><script>two</SCRIPT><script>three`,
	"<\u017fcript>long s</\u017fcript><script>x</\u017fcript >",
	"<script>x</scr\u0130pt></script>",
	`<scriptx>x</script>`,
	`<script-x>x</script>`,
	`<script_x>x</script>`,
	`<script>` + "\xff\xfe" + `</script>`,
	`<style>a{}</style><STYLE media="x">b{}</style ><stylex>c</style>`,
	`<style>unclosed`,
	"<\u017ftyle>x</style>",
	`<link rel="stylesheet"><LINK REL=STYLESHEET href=x><link rel="preload"><linkx rel=stylesheet>`,
	"<lin\u212a rel=stylesheet><lin\u212ax rel=stylesheet><link",
	"<link rel=\"\u017ftylesheet\">",
	`<img src=x><IMG><imgx><img_x><img-x><img>`,
	`<iframe></iframe><IFRAME src=x><iframex>`,
	`data-graph="abc" DATA-GRAPH="de" xdata-graph="no" -data-graph="yes" data-graph='single'`,
	`data-graph="unclosed`,
	`data-graph="a"data-graph="b"`,
	"\xc3data-graph=\"after non-ascii\"",
	`_data-graph="no"9data-graph="no" data-graph=""`,
	`data-graph="multi` + "\n" + `line"`,
	`<a data-graph="{&quot;x&quot;:1}">`,
}

func TestAnalyzeScannerMatchesRegexpEdgeCases(t *testing.T) {
	for i, html := range scannerEdgeCases {
		assertScannerMatchesRegexp(t, "edge-"+string(rune('a'+i%26)), []byte(html))
	}
}

func TestHasSrcAttributeMatchesRegexp(t *testing.T) {
	for _, attrs := range []string{
		"", "src=", " src=x", "\tsrc =x", "\nsrc\t=", "data-src=x", "xsrc=x", " srcx=1", " src", " \u017frc=x",
		" type=module src=/a.js", "\vsrc=x", "src\v=x", " SRC=x",
	} {
		if got, want := hasSrcAttribute(attrs), refSrcPattern.MatchString(attrs); got != want {
			t.Errorf("hasSrcAttribute(%q) = %t, want %t", attrs, got, want)
		}
	}
}

// pageWeightFragments are the pieces of the random documents below: real tag
// shapes, their near misses, and the case-folding and boundary traps.
var pageWeightFragments = []string{
	"<script>", "</script>", "<SCRIPT ", "</SCRIPT >", "</script\n>", "<script src=\"/a.js\">",
	"<script type=\"application/json\" id=\"feed-sidebar-data\">", "<script type=\"application/ld+json\">",
	"<script class=\"post-copy__payload\" type=\"application/json\">", "<scripts>", "</scripts>",
	"<style>", "</style>", "<STYLE media=all>", "</style >", "<link rel=\"stylesheet\" href=\"a.css\">",
	"<link rel=preload>", "<LINK REL=STYLESHEET>", "<linkx>", "<img src=x>", "<IMG>", "<imgx>",
	"<iframe>", "<iframex>", "data-graph=\"", "DATA-GRAPH=\"", "xdata-graph=\"", "\"", ">", "<", "/",
	" ", "\n", "\t", "a", "Z", "_", "-", "=", "src", " src=", "\u017f", "\u212a", "\xff", "\u00e9",
	"<lin", "<scr", "ipt", "</scr", "<\u017f", "</\u017f", "cript", "tyle", "data", "-graph=\"",
	"class=\"post h-entry\"", "feed h-feed", "{\"k\":[1,2,3]}", "var x = 1 < 2;",
}

func TestAnalyzeScannerMatchesRegexpRandomDocuments(t *testing.T) {
	rng := rand.New(rand.NewSource(2419)) //nolint:gosec // A fixed seed makes the corpus reproducible.
	for i := 0; i < 5000; i++ {
		var doc strings.Builder
		for n := rng.Intn(40); n >= 0; n-- {
			doc.WriteString(pageWeightFragments[rng.Intn(len(pageWeightFragments))])
		}
		assertScannerMatchesRegexp(t, "random", []byte(doc.String()))
	}
}

func FuzzAnalyzeScannerMatchesRegexp(f *testing.F) {
	for _, html := range scannerEdgeCases {
		f.Add([]byte(html))
	}
	f.Fuzz(func(t *testing.T, html []byte) {
		assertScannerMatchesRegexp(t, "fuzz", html)
	})
}

// TestAnalyzeScannerMatchesRegexpOnRealPages compares the scanner with the
// regular expressions on every page of a generated site. Set
// MARKATA_PAGEWEIGHT_DIFF_DIR to the site's output directory to run it.
func TestAnalyzeScannerMatchesRegexpOnRealPages(t *testing.T) {
	root := os.Getenv("MARKATA_PAGEWEIGHT_DIFF_DIR")
	if root == "" {
		t.Skip("set MARKATA_PAGEWEIGHT_DIFF_DIR to a generated output directory")
	}
	pages := 0
	var pageBytes int64
	var scannerTime, regexpTime time.Duration
	//nolint:gosec // The developer selects the directory to compare.
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.EqualFold(filepath.Ext(path), ".html") {
			return err
		}
		data, err := os.ReadFile(path) //nolint:gosec // Reads the developer-selected output tree.
		if err != nil {
			return err
		}
		limits := DefaultLimits()
		start := time.Now()
		got := Analyze(path, data, limits)
		scannerTime += time.Since(start)
		start = time.Now()
		want := analyzeWithRegexp(path, data, limits)
		regexpTime += time.Since(start)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: scanner differs from regexp\n got: %+v\nwant: %+v", path, got, want)
		}
		pages++
		pageBytes += int64(len(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("compared %d pages (%d bytes): scanner %v, regexp %v", pages, pageBytes, scannerTime, regexpTime)
}

// TestWrittenReportMatchesRegexpScan compares a page-weight report written by
// a cached build with a fresh, uncached scan that uses the original regular
// expressions. Set MARKATA_PAGEWEIGHT_REPORT to the report path; the output
// directory is two levels above it (<output>/.markata/page-weight.json).
func TestWrittenReportMatchesRegexpScan(t *testing.T) {
	reportPath := os.Getenv("MARKATA_PAGEWEIGHT_REPORT")
	if reportPath == "" {
		t.Skip("set MARKATA_PAGEWEIGHT_REPORT to a written page-weight.json")
	}
	data, err := os.ReadFile(reportPath) //nolint:gosec // The developer selects the report to check.
	if err != nil {
		t.Fatal(err)
	}
	var written Report
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Dir(filepath.Dir(reportPath))
	want := Report{
		SchemaVersion: SchemaVersion,
		Measurement:   "uncompressed_generated_html_source",
		Limits:        written.Limits,
		Pages:         []Page{},
	}
	//nolint:gosec // The developer selects the output tree to check.
	err = filepath.WalkDir(outputDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".markata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(path), ".html") {
			return nil
		}
		relative, err := filepath.Rel(outputDir, path)
		if err != nil {
			return err
		}
		page, err := os.ReadFile(path) //nolint:gosec // Reads the developer-selected output tree.
		if err != nil {
			return err
		}
		want.Pages = append(want.Pages, analyzeWithRegexp(relative, page, written.Limits))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range want.Pages {
		p := &want.Pages[i]
		want.Summary.TotalHTMLBytes += int64(p.HTMLBytes)
		want.Summary.LargestHTMLBytes = max(want.Summary.LargestHTMLBytes, p.HTMLBytes)
		if len(p.Findings) > 0 {
			want.Summary.WarnedPages++
			want.Summary.Findings += len(p.Findings)
		}
	}
	sort.Slice(want.Pages, func(i, j int) bool {
		if want.Pages[i].HTMLBytes != want.Pages[j].HTMLBytes {
			return want.Pages[i].HTMLBytes > want.Pages[j].HTMLBytes
		}
		return want.Pages[i].Path < want.Pages[j].Path
	})
	want.Summary.Pages = len(want.Pages)
	// Compare through JSON so that empty and nil finding lists match the file.
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	gotJSON, err := json.Marshal(written)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotJSON, wantJSON) {
		t.Fatalf("written report differs from an uncached regexp scan of %s", outputDir)
	}
	t.Logf("written report equals the uncached regexp scan: %d pages", want.Summary.Pages)
}
