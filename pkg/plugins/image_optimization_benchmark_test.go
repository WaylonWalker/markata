package plugins

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/buildcache"
	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

const (
	imageOptimizationProductionTargetOccurrences = 3689
	imageOptimizationProductionUniqueTargets     = 18
)

func TestImageOptimizationProductionShapeDeduplicatesDiskWorkAndKeepsContentCacheHits(t *testing.T) {
	plugin, manager, targets := newRepeatedImageOptimizationFixture(t)
	outputDir := manager.Config().OutputDir
	cacheDir := plugin.config.CacheDir
	for _, target := range targets {
		if err := plugin.optimizeTarget(outputDir, cacheDir, target); err != nil {
			t.Fatalf("baseline optimizeTarget() error = %v", err)
		}
	}
	if got := plugin.stats.variantsChecked; got != 2*imageOptimizationProductionTargetOccurrences {
		t.Fatalf("baseline variants checked = %d, want %d", got, 2*imageOptimizationProductionTargetOccurrences)
	}
	if plugin.stats.cacheHits != plugin.stats.variantsChecked || plugin.stats.encoderCalls != 0 {
		t.Fatalf("baseline cache-hit stats = %+v, want every repeated variant to hit without encoding", plugin.stats)
	}
	plugin.stats = imageOptimizationStats{}
	for index := range imageOptimizationProductionUniqueTargets {
		sourcePath := filepath.Join(outputDir, "images", fmt.Sprintf("photo-%02d.jpg", index))
		changedTime := time.Unix(1_600_000_000, 0)
		if err := os.Chtimes(sourcePath, changedTime, changedTime); err != nil {
			t.Fatalf("change source mtime for %s: %v", sourcePath, err)
		}
	}

	if err := plugin.Write(manager); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if got := plugin.stats.targetOccurrences; got != imageOptimizationProductionTargetOccurrences {
		t.Fatalf("target occurrences = %d, want %d", got, imageOptimizationProductionTargetOccurrences)
	}
	if got := plugin.stats.uniqueTargets; got != imageOptimizationProductionUniqueTargets {
		t.Fatalf("unique targets = %d, want %d", got, imageOptimizationProductionUniqueTargets)
	}
	if got := plugin.stats.variantsChecked; got != 2*imageOptimizationProductionUniqueTargets {
		t.Fatalf("variants checked = %d, want %d", got, 2*imageOptimizationProductionUniqueTargets)
	}
	if plugin.stats.cacheHits != plugin.stats.variantsChecked || plugin.stats.cacheMisses != 0 || plugin.stats.encoderCalls != 0 {
		t.Fatalf("cache-hit stats = %+v, want every unique variant to hit without encoding", plugin.stats)
	}
}

func BenchmarkImageOptimizationRepeatedTargetDiskWork(b *testing.B) {
	// Both cases use the current content-addressed cache. This compares repeated
	// and deduplicated target work in the current implementation; it is not a
	// historical before/after benchmark.
	for _, mode := range []string{"without-deduplication", "with-deduplication"} {
		b.Run(mode, func(b *testing.B) {
			plugin, manager, targets := newRepeatedImageOptimizationFixture(b)
			outputDir := manager.Config().OutputDir
			cacheDir := plugin.config.CacheDir
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				plugin.stats = imageOptimizationStats{}
				targetsToOptimize := targets
				if mode == "with-deduplication" {
					targetsToOptimize = deduplicateImageOptimizationTargets(outputDir, targets, plugin.config.Widths)
				}
				for _, target := range targetsToOptimize {
					if err := plugin.optimizeTarget(outputDir, cacheDir, target); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func BenchmarkImageOptimizationRewrittenPagesCache(b *testing.B) {
	const pageCount = 300
	pages := make([]string, pageCount)
	for i := range pages {
		var uniqueText strings.Builder
		uniqueText.Grow(20 << 10)
		for j := range 320 {
			digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%d", i, j)))
			fmt.Fprintf(&uniqueText, "%x", digest)
		}
		body := strings.Repeat("<p>Repeated site markup and shared descriptive words show up on each article page.</p>", 500)
		pages[i] = `<!doctype html><html><head><title>post</title></head><body><main><img src="https://dropper.waylonwalker.com/file/example.webp" width="320" height="180"><article>` + body + `<p>` + uniqueText.String() + `</p></article></main></body></html>`
	}

	for _, cached := range []bool{false, true} {
		name := "parse-and-rewrite"
		if cached {
			name = "gzip-rewrite-cache"
		}
		b.Run(name, func(b *testing.B) {
			plugin := NewImageOptimizationPlugin()
			plugin.config = defaultImageOptimizationConfig()
			plugin.availableFormats = nil
			manager := lifecycle.NewManager()
			var cache *buildcache.Cache
			if cached {
				cache = buildcache.New(b.TempDir())
				manager.Cache().Set("build_cache", cache)
			}
			makePosts := func() []*models.Post {
				posts := make([]*models.Post, pageCount)
				for i := range posts {
					posts[i] = &models.Post{Path: fmt.Sprintf("posts/%04d.md", i), Slug: fmt.Sprintf("posts/%04d", i), HTML: pages[i]}
				}
				return posts
			}
			if cached {
				if err := plugin.processRenderedPages(manager, makePosts()); err != nil {
					b.Fatal(err)
				}
			}

			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if err := plugin.processRenderedPages(manager, makePosts()); err != nil {
					b.Fatal(err)
				}
			}
			if cached {
				b.ReportMetric(float64(plugin.stats.rewriteCacheBytesRead)/float64(pageCount)/1024, "compressed-KiB/page")
			}
		})
	}
}

func BenchmarkImageOptimizationHashProductionSourceSet(b *testing.B) {
	root := b.TempDir()
	sizes := []int{56680, 140868, 6066, 7454}
	paths := make([]string, len(sizes))
	var totalBytes int
	for i, size := range sizes {
		paths[i] = filepath.Join(root, fmt.Sprintf("source-%d.bin", i))
		if err := os.WriteFile(paths[i], make([]byte, size), 0o600); err != nil {
			b.Fatal(err)
		}
		totalBytes += size
	}
	var hashSink string
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for _, path := range paths {
			var err error
			hashSink, err = hashImageSource(path)
			if err != nil {
				b.Fatal(err)
			}
		}
	}
	_ = hashSink
	b.ReportMetric(float64(totalBytes), "source-bytes/op")
}

func newRepeatedImageOptimizationFixture(tb testing.TB) (*ImageOptimizationPlugin, *lifecycle.Manager, []imageOptimizationTarget) {
	tb.Helper()
	root := tb.TempDir()
	outputDir := filepath.Join(root, "output")
	cacheDir := filepath.Join(root, "image-cache")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		tb.Fatal(err)
	}
	plugin := NewImageOptimizationPlugin()
	plugin.config = defaultImageOptimizationConfig()
	plugin.config.Widths = nil
	plugin.config.CacheDir = cacheDir
	plugin.availableFormats = []string{formatAVIF, formatWebP}
	plugin.avifencPath = "/fixture/bin/avifenc"
	plugin.cwebpPath = "/fixture/bin/cwebp"

	uniqueTargets := make([]imageOptimizationTarget, imageOptimizationProductionUniqueTargets)
	for index := range uniqueTargets {
		sourcePath := filepath.Join(outputDir, "images", fmt.Sprintf("photo-%02d.jpg", index))
		if err := os.MkdirAll(filepath.Dir(sourcePath), 0o700); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(sourcePath, []byte("fixture image"), 0o600); err != nil {
			tb.Fatal(err)
		}
		info, err := os.Stat(sourcePath)
		if err != nil {
			tb.Fatal(err)
		}
		sourceHash, err := hashImageSource(sourcePath)
		if err != nil {
			tb.Fatal(err)
		}
		src := fmt.Sprintf("/images/photo-%02d.jpg", index)
		uniqueTargets[index] = imageOptimizationTarget{Src: src}
		for _, format := range plugin.availableFormats {
			encoder := plugin.encoderPathForFormat(format)
			variant := buildImageVariants(sourcePath, format, nil)[0]
			if err := os.WriteFile(variant.Path, []byte("optimized fixture"), 0o600); err != nil {
				tb.Fatal(err)
			}
			cachePath := imageOptimizationCachePath(cacheDir, sourcePath, format, variant.Width, plugin.qualityForFormat(format), encoder)
			if err := writeImageCache(cachePath, sourcePath, info, sourceHash, format, variant.Width, plugin.qualityForFormat(format), encoder); err != nil {
				tb.Fatal(err)
			}
		}
	}

	targets := make([]imageOptimizationTarget, imageOptimizationProductionTargetOccurrences)
	for index := range targets {
		targets[index] = uniqueTargets[index%len(uniqueTargets)]
	}
	manager := lifecycle.NewManager()
	manager.Config().OutputDir = outputDir
	post := models.NewPost("production-shape.md")
	post.Extra = map[string]any{"image_optimization": targets}
	manager.SetPosts([]*models.Post{post})
	return plugin, manager, targets
}
