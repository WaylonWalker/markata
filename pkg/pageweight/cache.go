package pageweight

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/WaylonWalker/markata/internal/fileidentity"
)

// cacheSchema versions the cache file and the analysis that produced it.
// Change it whenever Analyze changes what it measures, or when a cached type
// (Page, Finding, pageCacheEntry, pageCacheFile, fileidentity.Identity)
// changes; TestCacheSchemaPinsCachedLayout fails until the new layout is
// recorded for the new schema.
const cacheSchema = 1

// CacheFileName is the name of the per-page cache in ScanOptions.CacheDir.
const CacheFileName = "page-weight-cache.gob"

// ScanOptions configures ScanWithOptions.
type ScanOptions struct {
	// CacheDir holds per-page measurements that later scans reuse. Empty
	// disables the cache.
	CacheDir string
}

// ScanStats tells how a scan got each page's measurements.
type ScanStats struct {
	Pages int
	// ReusedByIdentity pages were not read: their file identity (device,
	// inode, size, mode, mtime and ctime) matched the cache and predates the
	// previous scan by more than the timestamp resolution.
	ReusedByIdentity int
	// ReusedByHash pages were read, and their SHA-256 matched the cache.
	ReusedByHash int
	// Analyzed pages were measured from their bytes.
	Analyzed     int
	CacheWritten bool
	CacheError   error
}

type pageOutcome uint8

const (
	pageAnalyzed pageOutcome = iota
	pageReusedByIdentity
	pageReusedByHash
)

// pageCacheEntry holds the limit-independent measurements of one page. Findings
// are not cached: they are recomputed from the current limits.
type pageCacheEntry struct {
	Identity fileidentity.Identity
	Hash     [sha256.Size]byte
	Metrics  Page
}

type pageCacheFile struct {
	Schema   int
	Observed int64
	Pages    map[string]pageCacheEntry
}

// scanCache reuses page measurements from the previous scan.
type scanCache struct {
	path     string
	observed time.Time
	previous pageCacheFile
	next     map[string]pageCacheEntry
	dirty    bool
}

func openScanCache(dir string, observed time.Time) *scanCache {
	cache := &scanCache{
		path:     filepath.Join(dir, CacheFileName),
		observed: observed,
		next:     map[string]pageCacheEntry{},
	}
	data, err := os.ReadFile(cache.path)
	if err != nil {
		cache.dirty = true
		return cache
	}
	var previous pageCacheFile
	if gob.NewDecoder(bytes.NewReader(data)).Decode(&previous) != nil || previous.Schema != cacheSchema {
		cache.dirty = true
		return cache
	}
	cache.previous = previous
	return cache
}

// page returns the measurements of one page. It reads the identity before the
// bytes, so a page that changes during the scan is read again next time.
func (c *scanCache) page(file scanFile, limits Limits, readFile func(string) ([]byte, error)) (Page, pageCacheEntry, pageOutcome, error) {
	key := filepath.ToSlash(file.relative)
	previous, known := c.previous.Pages[key]
	var identity fileidentity.Identity
	if info, err := os.Lstat(file.path); err == nil && info.Mode().IsRegular() {
		identity = fileidentity.Read(info)
	}
	if known && identity.Inode != 0 && previous.Identity == identity &&
		identity.StableBefore(time.Unix(0, c.previous.Observed)) {
		return cachedPage(key, previous.Metrics, limits), previous, pageReusedByIdentity, nil
	}

	data, err := readFile(file.path)
	if err != nil {
		return Page{}, pageCacheEntry{}, pageAnalyzed, fmt.Errorf("read generated page %s: %w", file.path, err)
	}
	hash := sha256.Sum256(data)
	if known && previous.Hash == hash {
		return cachedPage(key, previous.Metrics, limits), pageCacheEntry{Identity: identity, Hash: hash, Metrics: previous.Metrics}, pageReusedByHash, nil
	}
	page := Analyze(file.relative, data, limits)
	metrics := page
	metrics.Path = ""
	metrics.Findings = nil
	return page, pageCacheEntry{Identity: identity, Hash: hash, Metrics: metrics}, pageAnalyzed, nil
}

// cachedPage rebuilds a page from cached measurements and the current limits.
func cachedPage(path string, metrics Page, limits Limits) Page {
	page := metrics
	page.Path = path
	page.Findings = []Finding{}
	addFindings(&page, limits)
	return page
}

func (c *scanCache) record(file scanFile, entry pageCacheEntry, outcome pageOutcome) {
	c.next[filepath.ToSlash(file.relative)] = entry
	if outcome != pageReusedByIdentity {
		c.dirty = true
	}
}

// save writes the cache when any entry changed. An unchanged cache keeps its
// earlier observation time, which is still a valid bound for its identities.
func (c *scanCache) save(pages int) (bool, error) {
	if !c.dirty && pages == len(c.previous.Pages) {
		return false, nil
	}
	var data bytes.Buffer
	if err := gob.NewEncoder(&data).Encode(pageCacheFile{
		Schema:   cacheSchema,
		Observed: c.observed.UnixNano(),
		Pages:    c.next,
	}); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(c.path), ".page-weight-cache-*.tmp")
	if err != nil {
		return false, err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data.Bytes()); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Rename(name, c.path); err != nil {
		return false, err
	}
	return true, nil
}
