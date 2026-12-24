// Package pageweight reports the uncompressed weight of generated HTML pages.
// It measures build artifacts, not network transfers or Core Web Vitals.
package pageweight

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// SchemaVersion identifies the JSON diagnostic schema.
const SchemaVersion = 1

const (
	pageKindPost   = "post"
	maxScanWorkers = 16
)

// Limits are uncompressed HTML-source budgets, in bytes.
type Limits struct {
	PostHTMLBytes     int `json:"post_html_bytes"`
	OtherHTMLBytes    int `json:"other_html_bytes"`
	EmbeddedJSONBytes int `json:"embedded_json_bytes"`
	InlineJSBytes     int `json:"inline_js_bytes"`
	SidebarJSONBytes  int `json:"sidebar_json_bytes"`
}

// DefaultLimits returns the non-failing initial warning thresholds.
func DefaultLimits() Limits {
	return Limits{
		PostHTMLBytes:     160 * 1024,
		OtherHTMLBytes:    320 * 1024,
		EmbeddedJSONBytes: 32 * 1024,
		InlineJSBytes:     24 * 1024,
		SidebarJSONBytes:  16 * 1024,
	}
}

// Finding is an actionable budget violation with a stable code.
type Finding struct {
	Code        string `json:"code"`
	Bytes       int    `json:"bytes"`
	BudgetBytes int    `json:"budget_bytes"`
	Advice      string `json:"advice"`
}

// Page contains per-document counters from the emitted HTML source.
type Page struct {
	Path                string    `json:"path"`
	Kind                string    `json:"kind"`
	HTMLBytes           int       `json:"html_bytes"`
	EmbeddedJSONBytes   int       `json:"embedded_json_bytes"`
	InlineJSBytes       int       `json:"inline_js_bytes"`
	InlineCSSBytes      int       `json:"inline_css_bytes"`
	PostCopyJSONBytes   int       `json:"post_copy_json_bytes"`
	SidebarJSONBytes    int       `json:"sidebar_json_bytes"`
	GraphAttributeBytes int       `json:"graph_attribute_bytes"`
	StylesheetLinks     int       `json:"stylesheet_links"`
	ExternalScripts     int       `json:"external_scripts"`
	ImageElements       int       `json:"image_elements"`
	IframeElements      int       `json:"iframe_elements"`
	Findings            []Finding `json:"findings"`
}

// Summary aggregates generated HTML analysis.
type Summary struct {
	Pages            int   `json:"pages"`
	WarnedPages      int   `json:"warned_pages"`
	Findings         int   `json:"findings"`
	TotalHTMLBytes   int64 `json:"total_html_bytes"`
	LargestHTMLBytes int   `json:"largest_html_bytes"`
}

// Report is a deterministic, local machine-readable build artifact.
type Report struct {
	SchemaVersion int     `json:"schema_version"`
	Measurement   string  `json:"measurement"`
	Limits        Limits  `json:"limits"`
	Summary       Summary `json:"summary"`
	Pages         []Page  `json:"pages"`
}

// Analyze counts emitted markup and identifies violations for one page.
func Analyze(path string, html []byte, limits Limits) Page {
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
	forEachRawTextElement(html, "script", func(rawAttrs, body []byte) {
		attrs := strings.ToLower(string(rawAttrs))
		size := len(body)
		if hasSrcAttribute(attrs) {
			p.ExternalScripts++
			return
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
	})
	forEachRawTextElement(html, "style", func(_, body []byte) {
		p.InlineCSSBytes += len(body)
	})
	forEachOpenTag(html, "link", func(tag []byte) {
		if bytes.Contains(bytes.ToLower(tag), []byte("stylesheet")) {
			p.StylesheetLinks++
		}
	})
	p.GraphAttributeBytes = graphAttributeBytes(html)
	p.ImageElements = countTagStarts(html, "img")
	p.IframeElements = countTagStarts(html, "iframe")

	addFindings(&p, limits)
	return p
}

// addFindings evaluates the markup budgets separately from collection.
func addFindings(p *Page, limits Limits) {
	htmlBudget := limits.OtherHTMLBytes
	if p.Kind == pageKindPost {
		htmlBudget = limits.PostHTMLBytes
	}
	if htmlBudget > 0 && p.HTMLBytes > htmlBudget {
		p.Findings = append(p.Findings, Finding{"HTML_OVER_BUDGET", p.HTMLBytes, htmlBudget,
			"Inspect repeated inline content, sidebars, embedded data, and large markup; move optional features to build-generated assets."})
	}
	if limits.EmbeddedJSONBytes > 0 && p.EmbeddedJSONBytes > limits.EmbeddedJSONBytes {
		p.Findings = append(p.Findings, Finding{"EMBEDDED_JSON_OVER_BUDGET", p.EmbeddedJSONBytes, limits.EmbeddedJSONBytes,
			"Split nonessential JSON into cacheable static data and load it only when its feature is opened."})
	}
	if limits.InlineJSBytes > 0 && p.InlineJSBytes > limits.InlineJSBytes {
		p.Findings = append(p.Findings, Finding{"INLINE_JS_OVER_BUDGET", p.InlineJSBytes, limits.InlineJSBytes,
			"Move reusable script logic into cacheable JS and initialize optional behavior on interaction."})
	}
	if limits.SidebarJSONBytes > 0 && p.SidebarJSONBytes > limits.SidebarJSONBytes {
		p.Findings = append(p.Findings, Finding{"SIDEBAR_JSON_OVER_BUDGET", p.SidebarJSONBytes, limits.SidebarJSONBytes,
			"Ship the current feed navigation in HTML, and fetch other feed membership lists only when selected."})
	}
}

type scanFile struct {
	path     string
	relative string
}

func analyzeGeneratedPages(files []scanFile, limits Limits, workerCount int, readFile func(string) ([]byte, error)) ([]Page, error) {
	pages, _, err := analyzeGeneratedPagesWithCache(files, limits, workerCount, readFile, nil)
	return pages, err
}

// analyzeGeneratedPagesWithCache analyzes files with a bounded worker pool.
// When cache is not nil, it reuses the metrics of unchanged pages and records
// the current entry of every page in cache.next.
func analyzeGeneratedPagesWithCache(files []scanFile, limits Limits, workerCount int, readFile func(string) ([]byte, error), cache *scanCache) ([]Page, ScanStats, error) {
	pages := make([]Page, len(files))
	stats := ScanStats{Pages: len(files)}
	if len(files) == 0 {
		return pages, stats, nil
	}
	if workerCount < 1 {
		workerCount = 1
	}
	if workerCount > len(files) {
		workerCount = len(files)
	}
	readErrors := make([]error, len(files))
	outcomes := make([]pageOutcome, len(files))
	var entries []pageCacheEntry
	if cache != nil {
		entries = make([]pageCacheEntry, len(files))
	}
	jobs := make(chan int)
	var workers sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				file := files[index]
				if cache == nil {
					data, err := readFile(file.path)
					if err != nil {
						readErrors[index] = fmt.Errorf("read generated page %s: %w", file.path, err)
						continue
					}
					pages[index] = Analyze(file.relative, data, limits)
					outcomes[index] = pageAnalyzed
					continue
				}
				page, entry, outcome, err := cache.page(file, limits, readFile)
				if err != nil {
					readErrors[index] = err
					continue
				}
				pages[index], entries[index], outcomes[index] = page, entry, outcome
			}
		}()
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	workers.Wait()

	// Report the first read failure in filepath.WalkDir order, independent of
	// which worker encounters it first.
	for _, err := range readErrors {
		if err != nil {
			return nil, stats, err
		}
	}
	for i, outcome := range outcomes {
		switch outcome {
		case pageReusedByIdentity:
			stats.ReusedByIdentity++
		case pageReusedByHash:
			stats.ReusedByHash++
		default:
			stats.Analyzed++
		}
		if cache != nil {
			cache.record(files[i], entries[i], outcome)
		}
	}
	return pages, stats, nil
}

// Scan checks generated HTML artifacts. It deliberately does not fetch assets or
// estimate compressed network transfer. Stable ordering makes agent diffs useful.
func Scan(outputDir string, limits Limits) (Report, error) {
	report, _, err := ScanWithOptions(outputDir, limits, ScanOptions{})
	return report, err
}

// ScanWithOptions is Scan with an optional per-page cache. The report is the
// same with and without a cache.
func ScanWithOptions(outputDir string, limits Limits, options ScanOptions) (Report, ScanStats, error) {
	return scanAt(outputDir, limits, options, time.Now())
}

// scanAt scans with observed as the time the scan started. File identities
// are reused only when they predate an earlier scan's observation.
func scanAt(outputDir string, limits Limits, options ScanOptions, observed time.Time) (Report, ScanStats, error) {
	report := Report{
		SchemaVersion: SchemaVersion,
		Measurement:   "uncompressed_generated_html_source",
		Limits:        limits,
		Pages:         []Page{},
	}
	files := make([]scanFile, 0)
	err := filepath.WalkDir(outputDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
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
		files = append(files, scanFile{path: path, relative: relative})
		return nil
	})
	if err != nil {
		return Report{}, ScanStats{}, fmt.Errorf("scan generated HTML in %s: %w", outputDir, err)
	}

	var cache *scanCache
	if options.CacheDir != "" {
		cache = openScanCache(options.CacheDir, observed)
	}
	pages, stats, err := analyzeGeneratedPagesWithCache(files, limits, pageWeightScanWorkerCount(), os.ReadFile, cache)
	if err != nil {
		return Report{}, ScanStats{}, fmt.Errorf("scan generated HTML in %s: %w", outputDir, err)
	}
	if cache != nil {
		stats.CacheWritten, stats.CacheError = cache.save(len(files))
	}

	report.Pages = pages
	for i := range report.Pages {
		p := &report.Pages[i]
		report.Summary.TotalHTMLBytes += int64(p.HTMLBytes)
		if p.HTMLBytes > report.Summary.LargestHTMLBytes {
			report.Summary.LargestHTMLBytes = p.HTMLBytes
		}
		if len(p.Findings) > 0 {
			report.Summary.WarnedPages++
			report.Summary.Findings += len(p.Findings)
		}
	}
	sort.Slice(report.Pages, func(i, j int) bool {
		if report.Pages[i].HTMLBytes != report.Pages[j].HTMLBytes {
			return report.Pages[i].HTMLBytes > report.Pages[j].HTMLBytes
		}
		return report.Pages[i].Path < report.Pages[j].Path
	})
	report.Summary.Pages = len(report.Pages)
	return report, stats, nil
}

// pageWeightScanWorkerCount bounds concurrent file reads and analysis work.
func pageWeightScanWorkerCount() int {
	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		return 1
	}
	if workers > maxScanWorkers {
		return maxScanWorkers
	}
	return workers
}

// WriteJSON publishes a stable, human-readable report at the caller's chosen path.
func WriteJSON(path string, report Report) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
