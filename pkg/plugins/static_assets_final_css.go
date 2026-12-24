package plugins

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/WaylonWalker/markata/internal/fileidentity"
	"github.com/WaylonWalker/markata/pkg/buildcache"
	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/logging"
	"github.com/WaylonWalker/markata/pkg/templates"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A versioned asset is immutable. Previous releases may still refer to it,
// so purge/minification must only process the unversioned working stylesheet.
var versionedCSSFilename = regexp.MustCompile(`\.[0-9a-fA-F]{8}\.css$`)

func isVersionedCSSFile(filePath string) bool {
	return versionedCSSFilename.MatchString(filepath.Base(filePath))
}

type finalCSSReplacement struct {
	matcher     *regexp.Regexp
	destination string
}

// rewriteCSSLinkReferences edits local stylesheet URLs without modifying
// authored prose, code, comments, external links, or unrelated link elements.
//
// html.Tokenizer reads <noscript> content as raw text, so that text is
// tokenized again: a no-JavaScript stylesheet fallback must get the same
// final hash as the deferred link beside it.
func rewriteCSSLinkReferences(input []byte, relativeHTML string, changes []finalCSSReplacement) ([]byte, error) {
	tokenizer := html.NewTokenizer(bytes.NewReader(input))
	var output bytes.Buffer
	inNoscript := false
	for {
		kind := tokenizer.Next()
		if kind == html.ErrorToken {
			if errors.Is(tokenizer.Err(), io.EOF) {
				return output.Bytes(), nil
			}
			return nil, fmt.Errorf("tokenize HTML for CSS references: %w", tokenizer.Err())
		}
		raw := tokenizer.Raw()
		if kind == html.TextToken && inNoscript {
			inner, err := rewriteCSSLinkReferences(raw, relativeHTML, changes)
			if err != nil {
				return nil, err
			}
			output.Write(inner)
			continue
		}
		inNoscript = false
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			output.Write(raw)
			continue
		}
		token := tokenizer.Token()
		if kind == html.StartTagToken && token.DataAtom == atom.Noscript {
			inNoscript = true
			output.Write(raw)
			continue
		}
		if token.DataAtom != atom.Link || !isStylesheetLink(token.Attr) {
			output.Write(raw)
			continue
		}
		changed := false
		for i := range token.Attr {
			if token.Attr[i].Key != pageStyleHref {
				continue
			}
			updated := rewriteLocalCSSHref(token.Attr[i].Val, relativeHTML, changes)
			if updated != token.Attr[i].Val {
				token.Attr[i].Val = updated
				changed = true
			}
		}
		if changed {
			output.WriteString(token.String())
		} else {
			output.Write(raw)
		}
	}
}

func isStylesheetLink(attrs []html.Attribute) bool {
	var rel, as string
	for _, attr := range attrs {
		switch attr.Key {
		case pageStyleRel:
			rel = strings.ToLower(attr.Val)
		case "as":
			as = attr.Val
		}
	}
	for _, item := range strings.Fields(rel) {
		if item == cssStylesheetRel || (item == "preload" && strings.EqualFold(as, "style")) {
			return true
		}
	}
	return false
}

// Match the resolved output-relative path against a *complete* registered
// asset name. An external URL or a coincidental filename suffix is not ours.
func rewriteLocalCSSHref(href, relativeHTML string, changes []finalCSSReplacement) string {
	u, err := url.Parse(href)
	if err != nil || u.IsAbs() || u.Host != "" || u.Opaque != "" || u.Path == "" || strings.HasPrefix(href, "//") {
		return href
	}
	local := strings.TrimPrefix(u.Path, "/")
	if !strings.HasPrefix(u.Path, "/") {
		local = path.Join(path.Dir(filepath.ToSlash(relativeHTML)), u.Path)
	}
	if !fs.ValidPath(local) {
		return href
	}
	for _, change := range changes {
		updated := change.matcher.ReplaceAllString(local, change.destination)
		if updated == local {
			continue
		}
		oldName := path.Base(u.Path)
		u.Path = strings.TrimSuffix(u.Path, oldName) + path.Base(updated)
		u.RawPath = ""
		return u.String()
	}
	return href
}

// reconcileFinalCSSAssets reconciles final published CSS with already-rendered
// HTML after purge and minification, including HTML restored from build cache.
func reconcileFinalCSSAssets(m *lifecycle.Manager, outputFS *os.Root, outputDir string) error {
	changes, finalHashes, err := collectFinalCSSChanges(m.AssetHashes(), outputFS, outputDir)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		return nil
	}
	started := time.Now()
	cachePath := finalCSSLinkCachePath(m.Config().ContentDir, outputDir)
	rules := finalCSSLinkRules(changes)
	previous := loadFinalCSSLinkCache(cachePath, rules, started)
	result, err := rewriteOutputCSSLinks(outputFS, outputDir, changes, previous, cachePath != "")
	if err != nil {
		return err
	}
	if err := refreshImageLibraryCSSOwnership(GetBuildCache(m), outputDir, result.updatedHTMLHashes); err != nil {
		return fmt.Errorf("refreshing CSS-rewritten image library ownership: %w", err)
	}
	for asset, hash := range finalHashes {
		m.SetAssetHash(asset, hash)
	}
	templates.SetAssetHashes(finalHashes)
	saveFinalCSSLinkCache(cachePath, finalCSSLinkCache{Rules: rules, Observed: time.Now(), Files: result.verified})
	logging.Component("static_assets").Phase("cleanup").Level("debug").Printf(
		"final CSS links: checked=%d reused=%d rewritten=%d html_bytes_read=%d duration=%s",
		result.checked, result.reused, len(result.updatedHTMLHashes), result.bytesRead, time.Since(started))
	return nil
}

func collectFinalCSSChanges(hashes map[string]string, outputFS *os.Root, outputDir string) ([]finalCSSReplacement, map[string]string, error) {
	paths := make([]string, 0, len(hashes))
	for asset := range hashes {
		if strings.EqualFold(filepath.Ext(asset), ".css") {
			paths = append(paths, asset)
		}
	}
	sort.Strings(paths)
	changes := make([]finalCSSReplacement, 0, len(paths))
	finalHashes := make(map[string]string)
	for _, asset := range paths {
		relative, err := outputRelativePath(outputDir, filepath.Join(outputDir, asset))
		if err != nil {
			return nil, nil, err
		}
		data, err := outputFS.ReadFile(relative)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("reading final stylesheet %s: %w", asset, err)
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(data))[:8]
		ext := filepath.Ext(asset)
		base := strings.TrimSuffix(filepath.ToSlash(asset), ext)
		matcher, err := regexp.Compile("^" + regexp.QuoteMeta(base) + `\.[0-9a-fA-F]{8}` + regexp.QuoteMeta(ext) + "$")
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, finalCSSReplacement{matcher: matcher, destination: base + "." + hash + ext})
		if hash != hashes[asset] {
			finalHashes[asset] = hash
		}
	}
	return changes, finalHashes, nil
}

type finalCSSLinkResult struct {
	updatedHTMLHashes map[string]string
	verified          map[string]fileidentity.Identity
	checked           int
	reused            int
	bytesRead         int64
}

// Read/write only output-root-confined regular HTML files. Preserve output
// unchanged when no link needs rewriting, including warm builds.
//
// Files are processed by a bounded worker pool (finalCSSLinkWorkers). Each
// file is handled by exactly one worker, so the read, rewrite, write, and
// identity checks for a path stay in the same order as before. A file whose
// bytes cannot contain an outdated fingerprinted stylesheet name skips the
// HTML tokenizer (see mayNeedCSSLinkRewrite).
func rewriteOutputCSSLinks(outputFS *os.Root, outputDir string, changes []finalCSSReplacement, previous finalCSSLinkCache, recordVerification bool) (finalCSSLinkResult, error) {
	result := finalCSSLinkResult{updatedHTMLHashes: make(map[string]string)}
	if recordVerification {
		result.verified = make(map[string]fileidentity.Identity, len(previous.Files))
	}
	var files []string
	err := filepath.WalkDir(outputDir, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(filePath), ".html") {
			return nil
		}
		relative, err := outputRelativePath(outputDir, filePath)
		if err != nil {
			return err
		}
		files = append(files, relative)
		return nil
	})
	if err != nil {
		return finalCSSLinkResult{}, fmt.Errorf("updating HTML CSS URLs: %w", err)
	}

	markers := finalCSSMarkers(changes)
	var (
		mu       sync.Mutex
		firstErr error
		failed   atomic.Bool
		wg       sync.WaitGroup
	)
	jobs := make(chan string)
	workers := finalCSSLinkWorkers()
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for relative := range jobs {
				if failed.Load() {
					continue
				}
				outcome, err := reconcileCSSLinksInFile(outputFS, relative, changes, markers, previous, recordVerification)
				mu.Lock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					failed.Store(true)
				} else {
					outcome.apply(&result, relative)
				}
				mu.Unlock()
			}
		}()
	}
	for _, relative := range files {
		jobs <- relative
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return finalCSSLinkResult{}, fmt.Errorf("updating HTML CSS URLs: %w", firstErr)
	}
	return result, nil
}

// finalCSSLinkWorkers bounds concurrent HTML reconciliation. The work is
// mostly read, tokenize, and write of independent files.
func finalCSSLinkWorkers() int {
	workers := runtime.GOMAXPROCS(0)
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	return workers
}

// finalCSSFileOutcome is one file's contribution to finalCSSLinkResult.
type finalCSSFileOutcome struct {
	reused      bool
	checked     bool
	bytesRead   int64
	updatedHash string
	verified    bool
	identity    fileidentity.Identity
}

func (o finalCSSFileOutcome) apply(result *finalCSSLinkResult, relative string) {
	if o.reused {
		result.reused++
	}
	if o.checked {
		result.checked++
		result.bytesRead += o.bytesRead
	}
	if o.updatedHash != "" {
		result.updatedHTMLHashes[relative] = o.updatedHash
	}
	if o.verified && result.verified != nil {
		result.verified[relative] = o.identity
	}
}

func reconcileCSSLinksInFile(outputFS *os.Root, relative string, changes []finalCSSReplacement, markers []finalCSSMarker, previous finalCSSLinkCache, recordVerification bool) (finalCSSFileOutcome, error) {
	var outcome finalCSSFileOutcome
	var before fileidentity.Identity
	if recordVerification {
		info, err := outputFS.Lstat(relative)
		if err != nil {
			return outcome, err
		}
		if !info.Mode().IsRegular() {
			return outcome, fmt.Errorf("HTML output is no longer a regular file: %s", relative)
		}
		before = fileidentity.Read(info)
		if before == previous.Files[relative] && before.StableBefore(previous.Observed) {
			outcome.reused = true
			outcome.verified = true
			outcome.identity = before
			return outcome, nil
		}
	}

	data, err := outputFS.ReadFile(relative)
	if err != nil {
		return outcome, err
	}
	outcome.checked = true
	outcome.bytesRead = int64(len(data))
	if mayNeedCSSLinkRewrite(data, markers) {
		after, err := rewriteCSSLinkReferences(data, relative, changes)
		if err != nil {
			return outcome, fmt.Errorf("reconcile CSS links in %s: %w", relative, err)
		}
		if !bytes.Equal(data, after) {
			if err := outputFS.WriteFile(relative, after, 0o644); err != nil {
				return outcome, err
			}
			outcome.updatedHash = buildcache.ContentHash(string(after))
		}
	}
	if before.Inode != 0 {
		if info, err := outputFS.Lstat(relative); err == nil {
			identity := fileidentity.Read(info)
			if identity == before {
				outcome.verified = true
				outcome.identity = identity
			}
		}
	}
	return outcome, nil
}

// finalCSSMarker is the byte form of one rule's final stylesheet name:
// stem "main." and extension ".css" around an 8-hex fingerprint, and the
// complete final name "main.0123abcd.css".
type finalCSSMarker struct {
	stem  []byte
	ext   []byte
	final []byte
	valid bool
}

func finalCSSMarkers(changes []finalCSSReplacement) []finalCSSMarker {
	markers := make([]finalCSSMarker, 0, len(changes))
	for _, change := range changes {
		name := path.Base(change.destination)
		ext := path.Ext(name)
		marker := finalCSSMarker{final: []byte(name)}
		if ext != "" && len(name) > len(ext)+8 {
			marker.stem = []byte(name[:len(name)-len(ext)-8])
			marker.ext = []byte(ext)
			marker.valid = true
		}
		markers = append(markers, marker)
	}
	return markers
}

// mayNeedCSSLinkRewrite reports whether data contains a fingerprinted name
// for a rule's stylesheet ("main.<8 hex>.css") other than the final one.
// Only then can rewriteCSSLinkReferences change the file, so the tokenizer
// is skipped otherwise. The check is conservative: any such name anywhere
// in the bytes, not only in stylesheet links, selects the full rewrite.
func mayNeedCSSLinkRewrite(data []byte, markers []finalCSSMarker) bool {
	for _, marker := range markers {
		if !marker.valid {
			return true
		}
		offset := 0
		for {
			index := bytes.Index(data[offset:], marker.stem)
			if index < 0 {
				break
			}
			start := offset + index
			hashStart := start + len(marker.stem)
			end := hashStart + 8 + len(marker.ext)
			if end <= len(data) && isHexDigits(data[hashStart:hashStart+8]) && bytes.Equal(data[hashStart+8:end], marker.ext) &&
				!bytes.Equal(data[start:end], marker.final) {
				return true
			}
			offset = hashStart
		}
	}
	return false
}

func isHexDigits(value []byte) bool {
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// refreshImageLibraryCSSOwnership keeps the image library's ownership hashes
// aligned with the final HTML after CSS links are rewritten in Cleanup. The
// images plugin registers its hashes during Write, so otherwise an unchanged
// warm build sees its own output as externally modified. Never adopt files
// that the image library did not already own.
func refreshImageLibraryCSSOwnership(cache *buildcache.Cache, outputDir string, updated map[string]string) error {
	if cache == nil || len(updated) == 0 {
		return nil
	}
	contentRoot, recordedOutput, owned := cache.GetImageLibraryOutputs()
	absoluteOutput, err := filepath.Abs(outputDir)
	if err != nil {
		return fmt.Errorf("resolve CSS output directory for ownership: %w", err)
	}
	if recordedOutput == "" || filepath.Clean(recordedOutput) != filepath.Clean(absoluteOutput) {
		return nil
	}
	changed := false
	for relative, hash := range updated {
		if _, ok := owned[filepath.Clean(relative)]; ok {
			owned[filepath.Clean(relative)] = hash
			changed = true
		}
	}
	if !changed {
		return nil
	}
	absolute := make(map[string]string, len(owned))
	for relative, hash := range owned {
		absolute[filepath.Join(absoluteOutput, relative)] = hash
	}
	cache.SetImageLibraryOutputs(contentRoot, absoluteOutput, absolute)
	// The build-cache plugin saves earlier in Cleanup. Persist this post-write
	// correction so a subsequent process also recognizes Markata-owned output.
	return cache.Save()
}
