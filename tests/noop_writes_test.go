package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/models"
)

// fileStamps records the modification time of every regular file below dir.
func fileStamps(t *testing.T, dir string) map[string]time.Time {
	t.Helper()
	stamps := make(map[string]time.Time)
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		stamps[path] = info.ModTime()
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", dir, err)
	}
	return stamps
}

// backdateTree sets an old mtime on every file so that a rewrite during the
// next build is visible even on filesystems with coarse timestamps.
func backdateTree(t *testing.T, dir string) {
	t.Helper()
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for path := range fileStamps(t, dir) {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatalf("chtimes %s: %v", path, err)
		}
	}
}

func rewrittenFiles(t *testing.T, before, after map[string]time.Time) []string {
	t.Helper()
	var changed []string
	for path, stamp := range after {
		if old, ok := before[path]; !ok || !old.Equal(stamp) {
			changed = append(changed, path)
		}
	}
	sort.Strings(changed)
	return changed
}

// TestNoopWarmBuild_KeepsBuildCacheAndStaticOutputs verifies that a warm
// build with no source changes does not rewrite the build cache or copied
// static assets, so their modification times stay stable.
func TestNoopWarmBuild_KeepsBuildCacheAndStaticOutputs(t *testing.T) {
	site := newCacheSite(t)
	for i := 1; i <= 3; i++ {
		site.addPost(fmt.Sprintf("post-%d.md", i), fmt.Sprintf(`---
title: Post %d
slug: post-%d
published: true
date: 2024-01-%02d
tags:
  - blog
---
# Post %d

Content for post %d.`, i, i, i, i, i))
	}
	staticDir := filepath.Join(site.contentDir, "static", "nested")
	if err := os.MkdirAll(staticDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "logo.svg"), []byte("<svg></svg>"), 0o600); err != nil {
		t.Fatal(err)
	}
	feeds := []models.FeedConfig{{
		Slug: "blog", Title: "Blog", Filter: "published == True", Sort: "date",
		Formats: models.FeedFormats{HTML: true, RSS: true},
	}}

	// Two builds settle every cache; the third is the measured no-op.
	site.buildWithCacheAndFeeds(feeds)
	site.buildWithCacheAndFeeds(feeds)

	backdateTree(t, site.cacheDir)
	backdateTree(t, site.outputDir)
	cacheBefore := fileStamps(t, site.cacheDir)
	outputBefore := fileStamps(t, site.outputDir)

	site.buildWithCacheAndFeeds(feeds)

	cacheFile := filepath.Join(site.cacheDir, "build-cache.json")
	if _, ok := cacheBefore[cacheFile]; !ok {
		t.Fatalf("expected %s after warm builds", cacheFile)
	}
	for _, path := range rewrittenFiles(t, cacheBefore, fileStamps(t, site.cacheDir)) {
		if path == cacheFile {
			t.Errorf("no-op build rewrote %s", cacheFile)
		}
	}

	rewritten := rewrittenFiles(t, outputBefore, fileStamps(t, site.outputDir))
	for _, path := range rewritten {
		t.Logf("rewritten: %s", path)
	}
	for _, want := range []string{
		filepath.Join(site.outputDir, "nested", "logo.svg"),
	} {
		for _, path := range rewritten {
			if path == want {
				t.Errorf("no-op build rewrote unchanged static asset %s", want)
			}
		}
	}
}
