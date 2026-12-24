package plugins

import (
	"image"
	_ "image/gif"  // Register GIF dimensions for local image metadata.
	_ "image/jpeg" // Register JPEG dimensions for local image metadata.
	_ "image/png"  // Register PNG dimensions for local image metadata.
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/templates"

	_ "golang.org/x/image/webp" // Register WebP dimensions for local image metadata.
)

// imageDimensionResolver reads intrinsic image dimensions from build-time
// metadata only: explicit w/h URL parameters, or the header of a site-local
// file. It never makes a network request; unknown dimensions are omitted.
type imageDimensionResolver struct {
	siteURL string
	roots   []string
	cache   sync.Map // map[string]imageDimensions
}

type imageDimensions struct {
	width, height int
}

func newImageDimensionResolver(config *lifecycle.Config) *imageDimensionResolver {
	r := &imageDimensionResolver{siteURL: strings.TrimSuffix(getSiteURL(config), "/")}
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" || seen[dir] {
			return
		}
		seen[dir] = true
		r.roots = append(r.roots, dir)
	}
	add((&StaticAssetsPlugin{}).projectStaticDir(config))
	add(StaticDir)
	if config != nil {
		add(config.ContentDir)
		add(config.OutputDir)
	}
	return r
}

// dimensions returns the intrinsic width and height of rawURL when known.
func (r *imageDimensionResolver) dimensions(rawURL string) (width, height int, ok bool) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return 0, 0, false
	}
	if cached, found := r.cache.Load(rawURL); found {
		d := cached.(imageDimensions) //nolint:errcheck // the cache only stores imageDimensions
		return d.width, d.height, d.width > 0 && d.height > 0
	}
	d := r.lookup(rawURL)
	r.cache.Store(rawURL, d)
	return d.width, d.height, d.width > 0 && d.height > 0
}

func (r *imageDimensionResolver) lookup(rawURL string) imageDimensions {
	if w, h, ok := templates.MediaDimensionsFromURL(rawURL); ok && w > 0 && h > 0 {
		return imageDimensions{w, h}
	}
	local, ok := r.localPath(rawURL)
	if !ok {
		return imageDimensions{}
	}
	for _, root := range r.roots {
		file, err := os.Open(filepath.Join(root, filepath.FromSlash(local)))
		if err != nil {
			continue
		}
		config, _, err := image.DecodeConfig(file)
		_ = file.Close()
		if err == nil && config.Width > 0 && config.Height > 0 {
			return imageDimensions{config.Width, config.Height}
		}
	}
	return imageDimensions{}
}

// localFile returns the first site source file for a clean local path and its
// intrinsic width (0 when it is not a decodable image).
func (r *imageDimensionResolver) localFile(local string) (file string, width int) {
	for _, root := range r.roots {
		candidate := filepath.Join(root, filepath.FromSlash(local))
		handle, err := os.Open(candidate)
		if err != nil {
			continue
		}
		config, _, err := image.DecodeConfig(handle)
		_ = handle.Close()
		if err == nil {
			return candidate, config.Width
		}
	}
	return "", 0
}

// localPath maps a root-relative ("/img/a.png") or same-origin URL to a clean
// site path. A document-relative URL ("photo.jpg") depends on the page that
// uses it, so it is ambiguous here and is not resolved: reading it against the
// site roots could measure an unrelated file.
func (r *imageDimensionResolver) localPath(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Opaque != "" {
		return "", false
	}
	if u.Host == "" && (u.Scheme != "" || !strings.HasPrefix(u.Path, "/")) {
		return "", false
	}
	if u.Host != "" {
		site, err := url.Parse(r.siteURL)
		if err != nil || site.Host == "" || !strings.EqualFold(site.Host, u.Host) {
			return "", false
		}
	}
	clean := strings.TrimPrefix(path.Clean("/"+u.Path), "/")
	if clean == "" || clean == "." || strings.HasPrefix(clean, "..") {
		return "", false
	}
	return clean, true
}
