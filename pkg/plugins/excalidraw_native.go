package plugins

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"

	"github.com/WaylonWalker/markata/pkg/excalidrawsvg"
	"github.com/WaylonWalker/markata/pkg/visualizations"
)

const maxExcalidrawSceneBytes = excalidrawsvg.MaxSceneBytes

// excalidrawDiagnosticReporter is implemented by renderers that can explain
// what they approximated, so the plugin can log it with the post path.
// Diagnostics hands over the notes of the latest render of source and
// forgets them, so the renderer holds no notes between renders.
type excalidrawDiagnosticReporter interface {
	Diagnostics(source string) []string
}

// nativeExcalidrawRenderer renders scenes with the pure-Go port of
// Excalidraw's exporter. It never starts a browser or subprocess.
type nativeExcalidrawRenderer struct {
	darkMode bool
	version  string

	mu          sync.Mutex
	diagnostics map[[32]byte][]string
}

func newNativeExcalidrawRenderer(darkMode bool) (*nativeExcalidrawRenderer, error) {
	fonts, err := visualizations.ExcalidrawRendererVersion()
	if err != nil {
		return nil, err
	}
	return &nativeExcalidrawRenderer{
		darkMode:    darkMode,
		version:     excalidrawVersionForTheme(excalidrawsvg.Version+":"+fonts, darkMode),
		diagnostics: map[[32]byte][]string{},
	}, nil
}

func (r *nativeExcalidrawRenderer) ID() string      { return "excalidraw-native" }
func (r *nativeExcalidrawRenderer) Version() string { return r.version }
func (r *nativeExcalidrawRenderer) Close() error    { return nil }

// SVGPolicy lets embedded raster images through the shared validator under
// its explicit, bounded inline-image policy.
func (r *nativeExcalidrawRenderer) SVGPolicy() visualizations.SVGPolicy {
	return visualizations.SVGPolicyInlineRasterImages
}

func (r *nativeExcalidrawRenderer) RenderSVG(_ context.Context, req visualizations.Request) ([]byte, error) {
	if len(req.Source) > maxExcalidrawSceneBytes {
		return nil, fmt.Errorf("scene JSON exceeds the %d-byte Excalidraw input limit", maxExcalidrawSceneBytes)
	}
	if _, err := validateExcalidrawSceneForMode(req.Source, true); err != nil {
		return nil, err
	}
	result, err := excalidrawsvg.Render([]byte(req.Source), excalidrawsvg.Options{DarkMode: r.darkMode, MaxBytes: visualizations.MaxSVGBytes})
	if err != nil {
		return nil, fmt.Errorf("native Excalidraw renderer: %w", err)
	}
	if len(result.Diagnostics) > 0 {
		r.mu.Lock()
		r.diagnostics[sha256.Sum256([]byte(req.Source))] = result.Diagnostics
		r.mu.Unlock()
	}
	return result.SVG, nil
}

func (r *nativeExcalidrawRenderer) Diagnostics(source string) []string {
	key := sha256.Sum256([]byte(source))
	r.mu.Lock()
	defer r.mu.Unlock()
	notes := r.diagnostics[key]
	delete(r.diagnostics, key)
	return notes
}

// autoExcalidrawRenderer prefers a matching editor artifact and otherwise
// renders natively. It never starts a browser: Chromium is reachable only
// through an explicit mode = "chromium".
type autoExcalidrawRenderer struct {
	cached  *cachedExcalidrawRenderer
	native  *nativeExcalidrawRenderer
	version string
}

func newAutoExcalidrawRenderer(darkMode bool) (excalidrawSVGRenderer, error) {
	cached, err := newCachedExcalidrawRenderer(excalidrawModeAuto, darkMode)
	if err != nil {
		return nil, err
	}
	native, err := newNativeExcalidrawRenderer(darkMode)
	if err != nil {
		return nil, err
	}
	typed, ok := cached.(*cachedExcalidrawRenderer)
	if !ok {
		return nil, errors.New("unexpected cached Excalidraw renderer type")
	}
	return &autoExcalidrawRenderer{
		cached:  typed,
		native:  native,
		version: typed.Version() + "|" + native.Version(),
	}, nil
}

func (r *autoExcalidrawRenderer) ID() string      { return "excalidraw-auto" }
func (r *autoExcalidrawRenderer) Version() string { return r.version }
func (r *autoExcalidrawRenderer) Close() error    { return nil }

// SVGPolicy is the looser inline-raster policy because native renders of
// scenes with images need it. RenderSVG only returns an editor artifact that
// also passes the strict policy, so cached artifacts never rely on it.
func (r *autoExcalidrawRenderer) SVGPolicy() visualizations.SVGPolicy {
	return visualizations.SVGPolicyInlineRasterImages
}

func (r *autoExcalidrawRenderer) RenderSVG(ctx context.Context, req visualizations.Request) ([]byte, error) {
	// A matching editor artifact wins. A missing, stale, or unreadable
	// artifact is only a cache miss: render the scene natively instead. So
	// is an artifact that fails the strict policy cached mode applies.
	if !excalidrawSceneHasImages(req.Source) {
		if svg, err := r.cached.RenderSVG(ctx, req); err == nil {
			if _, strictErr := visualizations.NewSVGAsset(svg); strictErr == nil {
				return svg, nil
			}
		}
	}
	return r.native.RenderSVG(ctx, req)
}

func (r *autoExcalidrawRenderer) Diagnostics(source string) []string {
	return r.native.Diagnostics(source)
}

func excalidrawSceneHasImages(source string) bool {
	_, err := validateExcalidrawSceneForMode(source, false)
	return err != nil && errors.Is(err, errExcalidrawImageElement)
}
