package pageweight

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestAnalyzePostAndActionableFindings(t *testing.T) {
	limits := Limits{PostHTMLBytes: 60, OtherHTMLBytes: 10000, EmbeddedJSONBytes: 10, InlineJSBytes: 10, SidebarJSONBytes: 10}
	html := []byte(`<article class="post h-entry"></article><script type="application/json" id="feed-sidebar-data">{"posts":[1,2,3,4,5]}</script><script src="/js/app.js"></script><script>var startup = "extra work";</script><img src="x"><link rel="stylesheet" href="a.css">`)
	page := Analyze("posts/a/index.html", html, limits)
	if page.Kind != "post" || page.ExternalScripts != 1 || page.StylesheetLinks != 1 || page.ImageElements != 1 {
		t.Fatalf("unexpected page counters: %+v", page)
	}
	if page.SidebarJSONBytes == 0 || page.EmbeddedJSONBytes == 0 || page.InlineJSBytes == 0 {
		t.Fatalf("missing inline measurements: %+v", page)
	}
	want := []string{"HTML_OVER_BUDGET", "EMBEDDED_JSON_OVER_BUDGET", "INLINE_JS_OVER_BUDGET", "SIDEBAR_JSON_OVER_BUDGET"}
	codes := make([]string, 0, len(page.Findings))
	for _, f := range page.Findings {
		if f.Advice == "" || f.BudgetBytes <= 0 || f.Bytes <= f.BudgetBytes {
			t.Fatalf("invalid finding: %+v", f)
		}
		codes = append(codes, f.Code)
	}
	if !reflect.DeepEqual(codes, want) {
		t.Fatalf("finding codes = %v, want %v", codes, want)
	}
}

func TestScanDeterministicAndReportNotScanned(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"b/index.html":          "<html><body>short</body></html>",
		"a/index.html":          "<html><body>" + strings.Repeat("x", 150) + "</body></html>",
		".markata/ignored.html": strings.Repeat("x", 100000),
		"binary.txt":            "not HTML",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	limits := Limits{OtherHTMLBytes: 100}
	first, err := Scan(root, limits)
	if err != nil {
		t.Fatal(err)
	}
	if first.Summary.Pages != 2 || first.Summary.WarnedPages != 1 || first.Pages[0].Path != "a/index.html" {
		t.Fatalf("unexpected report: %+v", first)
	}
	out := filepath.Join(root, ".markata", "page-weight.json")
	if err := WriteJSON(out, first); err != nil {
		t.Fatal(err)
	}
	second, err := Scan(root, limits)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("reports are not deterministic")
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Report
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Measurement != "uncompressed_generated_html_source" || decoded.SchemaVersion != SchemaVersion {
		t.Fatalf("unexpected serialized report: %+v", decoded)
	}
}

func TestNoWarningsOnSmallPage(t *testing.T) {
	p := Analyze("index.html", []byte("<h1>Hi</h1>"), DefaultLimits())
	if len(p.Findings) != 0 {
		t.Fatalf("unexpected findings: %+v", p.Findings)
	}
}

func TestScanParallelMatchesSerial(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 48; i++ {
		name := filepath.Join(root, "posts", strings.Repeat("a", i%5), filepath.FromSlash("post"+strings.Repeat("x", i%11)+"/index.html"))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		body := `<article class="post h-entry"><script>var value = "` + strings.Repeat("x", i*13) + `";</script></article>`
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	serial, err := Scan(root, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	runtime.GOMAXPROCS(4)
	parallel, err := Scan(root, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(serial, parallel) {
		t.Fatal("parallel scan report differs from single-worker report")
	}
}

func TestScanMissingOutputReturnsActionableError(t *testing.T) {
	_, err := Scan(filepath.Join(t.TempDir(), "missing"), DefaultLimits())
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Scan() error = %v, want an os.ErrNotExist wrapper", err)
	}
}

func TestScanReadErrorsAreDeterministic(t *testing.T) {
	files := []scanFile{
		{path: "a.html", relative: "a.html"},
		{path: "z.html", relative: "z.html"},
	}
	zRead := make(chan struct{})
	readFile := func(path string) ([]byte, error) {
		if filepath.Base(path) == "a.html" {
			<-zRead
		} else {
			close(zRead)
		}
		return nil, os.ErrPermission
	}
	_, err := analyzeGeneratedPages(files, DefaultLimits(), 2, readFile)
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("analyzeGeneratedPages() error = %v, want an os.ErrPermission wrapper", err)
	}
	if !strings.Contains(err.Error(), "read generated page a.html") {
		t.Fatalf("first reported read error = %v, want a.html from traversal order", err)
	}
}

func TestPageWeightScanWorkerCountIsBounded(t *testing.T) {
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	if got := pageWeightScanWorkerCount(); got != 1 {
		t.Fatalf("worker count at GOMAXPROCS=1 = %d, want 1", got)
	}
	runtime.GOMAXPROCS(maxScanWorkers + 4)
	if got := pageWeightScanWorkerCount(); got != maxScanWorkers {
		t.Fatalf("worker count at high GOMAXPROCS = %d, want capped at %d", got, maxScanWorkers)
	}
}
