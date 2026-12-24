// Package plugins provides lifecycle plugins for markata-go.
package plugins

import (
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/templates"
)

// MDVideoPlugin converts video images to HTML video elements and images of
// enabled 3D model formats (STL, 3MF) to click-to-load browser viewers.
// It runs at the render stage (late priority, after markdown conversion).
//
// Example input (markdown):
//
//	![Video description](video.mp4)
//
// Example output (HTML):
//
//	<video data-authored-autoplay="true" loop muted playsinline controls preload="none" class="md-video" style="margin-inline:auto">
//	  <source src="video.mp4" type="video/mp4">
//	  Your browser does not support the video tag.
//	</video>
const mdVideoPreloadNone = "none"

type MDVideoPlugin struct {
	config models.MDVideoConfig

	// modelAssetsDir is the published asset root used to read local 3MF
	// thumbnails. Empty disables build-time model posters.
	modelAssetsDir string
	modelPosters   threeMFPosterSet
}

// NewMDVideoPlugin creates a new MDVideoPlugin with default settings.
func NewMDVideoPlugin() *MDVideoPlugin {
	return &MDVideoPlugin{
		config: models.NewMDVideoConfig(),
	}
}

// Name returns the unique name of the plugin.
func (p *MDVideoPlugin) Name() string {
	return "md_video"
}

// Priority returns the plugin's priority for a given stage.
// This plugin runs after render_markdown (which has default priority 0).
func (p *MDVideoPlugin) Priority(stage lifecycle.Stage) int {
	switch stage {
	case lifecycle.StageRender:
		return lifecycle.PriorityLate // Run after render_markdown
	case lifecycle.StageWrite:
		// Publish model posters before image optimization reads output images.
		return lifecycle.PriorityEarly
	default:
		return lifecycle.PriorityDefault
	}
}

// Configure reads configuration options for the plugin from config.Extra.
// Configuration is expected under the "md_video" key.
func (p *MDVideoPlugin) Configure(m *lifecycle.Manager) error {
	config := m.Config()
	p.modelAssetsDir = (&StaticAssetsPlugin{}).projectStaticDir(config)
	p.modelPosters.reset()
	if config.Extra == nil {
		return nil
	}

	// Check for md_video config in Extra
	mdVideoConfig, ok := config.Extra["md_video"]
	if !ok {
		return nil
	}

	// Handle map configuration
	if cfgMap, ok := mdVideoConfig.(map[string]interface{}); ok {
		if enabled, ok := cfgMap["enabled"].(bool); ok {
			p.config.Enabled = enabled
		}
		if videoClass, ok := cfgMap["video_class"].(string); ok && videoClass != "" {
			p.config.VideoClass = videoClass
		}
		if controls, ok := cfgMap["controls"].(bool); ok {
			p.config.Controls = controls
		}
		if autoplay, ok := cfgMap["autoplay"].(bool); ok {
			p.config.Autoplay = autoplay
		}
		if loop, ok := cfgMap["loop"].(bool); ok {
			p.config.Loop = loop
		}
		if muted, ok := cfgMap["muted"].(bool); ok {
			p.config.Muted = muted
		}
		if playsinline, ok := cfgMap["playsinline"].(bool); ok {
			p.config.Playsinline = playsinline
		}
		if preload, ok := cfgMap["preload"].(string); ok && preload != "" {
			p.config.Preload = preload
		}
		if raw, present := cfgMap["model_navigation"]; present {
			layout, err := parseModelNavigation(raw)
			if err != nil {
				return err
			}
			p.config.ModelNavigation = layout
		}

		// Handle video_extensions as []interface{} or []string
		switch extensions := cfgMap["video_extensions"].(type) {
		case []interface{}:
			p.config.VideoExtensions = make([]string, 0, len(extensions))
			for _, ext := range extensions {
				if s, ok := ext.(string); ok {
					p.config.VideoExtensions = append(p.config.VideoExtensions, s)
				}
			}
		case []string:
			p.config.VideoExtensions = extensions
		}
	}

	return nil
}

// Render processes video image tags in the rendered HTML for all posts.
func (p *MDVideoPlugin) Render(m *lifecycle.Manager) error {
	if !p.config.Enabled {
		return nil
	}

	posts := m.FilterPosts(func(post *models.Post) bool {
		if post.Skip || post.ArticleHTML == "" {
			return false
		}
		return strings.Contains(post.ArticleHTML, "<img") || strings.Contains(strings.ToLower(post.ArticleHTML), "<video")
	})

	return m.ProcessPostsSliceConcurrently(posts, p.processPost)
}

// imgTagRegex matches <img> tags and captures src and alt attributes.
// It handles both src="..." and alt="..." in either order.
var imgTagRegex = regexp.MustCompile(`<img\s+([^>]*)>`)

// linkedSTLImageRegex matches a Markdown link whose only content is an image.
// Authored destinations are preserved; generated lightbox links become the
// inline model trigger instead of opening the STL file separately.
var linkedSTLImageRegex = regexp.MustCompile(`(?is)<a\b([^>]*)>\s*(<img\s+[^>]*>)\s*</a\s*>`)

var videoTagRegex = regexp.MustCompile(`(?i)<video\b[^>]*>`)

var videoBlockRegex = regexp.MustCompile(`(?is)<video\b[^>]*>.*?</video\s*>`)

var videoAutoplayAttrRegex = regexp.MustCompile(`(?i)\s+autoplay(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+))?`)

var videoPreloadAttrRegex = regexp.MustCompile(`(?i)\s+preload\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)

var videoGeometryAttrRegex = regexp.MustCompile(`(?i)\s+(?:height|style)\s*=`)

var videoPosterAttrRegex = regexp.MustCompile(`(?i)\s+poster\s*=`)

var videoSourceRegex = regexp.MustCompile(`(?i)<source\b[^>]*\bsrc\s*=\s*(?:"([^"]+)"|'([^']+)')[^>]*>`)

var videoSrcRegex = regexp.MustCompile(`(?i)\bsrc\s*=\s*(?:"([^"]+)"|'([^']+)')`)

// srcAttrRegex extracts the src attribute value.
var srcAttrRegex = regexp.MustCompile(`src="([^"]*)"`)

// altAttrRegex extracts the alt attribute value.
var altAttrRegex = regexp.MustCompile(`alt="([^"]*)"`)

const (
	dropperSTLPosterWidth  = 768
	dropperSTLPosterHeight = 576
)

// Registered model adapter names. They match the browser registry in
// md-3d-model.js.
const (
	modelFormatSTL     = "stl"
	modelFormat3MF     = "3mf"
	modelSourceDirect  = "direct"
	modelSourceDropper = "dropper"
)

// modelPreviewFormat identifies enabled browser preview adapters. Keep this list
// limited to formats that have a bundled, tested viewer implementation. A
// sliced .gcode.3mf print job is not a mesh and stays an ordinary image.
func modelPreviewFormat(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".stl":
		return modelFormatSTL
	case ".3mf":
		if isSliced3MFName(filename) {
			return ""
		}
		return modelFormat3MF
	default:
		return ""
	}
}

// modelURLFormat returns the enabled adapter for a model URL's path.
func modelURLFormat(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return modelPreviewFormat(u.Path)
}

var dropperSTLTransformQueryKeys = strings.Fields("w h width height format fit crop crop_x crop_y crop_w crop_h x y cw ch quality q at so eo du start end duration time t")

// processPost processes a single post's HTML for video image tags.
func (p *MDVideoPlugin) processPost(post *models.Post) error {
	// Skip posts marked as skip or with no HTML content
	if post.Skip || post.ArticleHTML == "" {
		return nil
	}

	p.normalizeVideoTags(post)
	if !strings.Contains(post.ArticleHTML, "<img") {
		return nil
	}

	// Replace model images before checking for video extensions.
	post.ArticleHTML = replaceModelImages(post.ArticleHTML, modelWidgetOptions{
		navigation: p.modelNavigation(post),
		localModel: p.localModelResolver(post),
	})
	p.replaceVideoImages(post)
	return nil
}

// normalizeVideoTags applies the video defaults to raw <video> elements.
func (p *MDVideoPlugin) normalizeVideoTags(post *models.Post) {
	if !strings.Contains(strings.ToLower(post.ArticleHTML), "<video") {
		return
	}
	post.ArticleHTML = videoBlockRegex.ReplaceAllStringFunc(post.ArticleHTML, func(block string) string {
		tag := videoTagRegex.FindString(block)
		if tag == "" {
			return block
		}
		normalized := p.normalizeVideoTag(post, tag, block)
		return strings.Replace(block, tag, normalized, 1)
	})
}

// replaceVideoImages converts images with video file extensions into <video>
// elements. Model images are handled separately by replaceModelImages.
func (p *MDVideoPlugin) replaceVideoImages(post *models.Post) {
	if !strings.Contains(post.ArticleHTML, "<img") {
		return
	}
	result := imgTagRegex.ReplaceAllStringFunc(post.ArticleHTML, func(match string) string {
		// Extract src attribute
		srcMatch := srcAttrRegex.FindStringSubmatch(match)
		if len(srcMatch) < 2 {
			return match // No src found, leave unchanged
		}
		src := srcMatch[1]

		// Check if src ends with a video extension
		if !p.isVideoURL(src) {
			return match // Not a video, leave unchanged
		}

		// Extract alt attribute (optional)
		alt := ""
		altMatch := altAttrRegex.FindStringSubmatch(match)
		if len(altMatch) >= 2 {
			alt = altMatch[1]
		}

		// Build the video tag
		return p.buildVideoTag(post, src, alt)
	})

	post.ArticleHTML = result
}

// modelNavigation resolves the author default for 3D viewer navigation:
// valid post frontmatter first, then site configuration, then "auto".
// A reader's saved browser choice still overrides both.
func (p *MDVideoPlugin) modelNavigation(post *models.Post) string {
	if post != nil && post.Extra != nil {
		if raw, ok := post.Extra["model_navigation"].(string); ok {
			if layout, valid := models.NormalizeModelNavigation(raw); valid {
				return layout
			}
		}
	}
	if layout, valid := models.NormalizeModelNavigation(p.config.ModelNavigation); valid {
		return layout
	}
	return models.ModelNavigationAuto
}

// parseModelNavigation validates a configured md_video.model_navigation
// value. Non-strings and unknown layouts are configuration errors.
func parseModelNavigation(raw interface{}) (string, error) {
	navigation, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("md_video.model_navigation must be a string, got %T; use one of %s", raw, strings.Join(models.ModelNavigationLayouts, ", "))
	}
	layout, valid := models.NormalizeModelNavigation(navigation)
	if !valid {
		return "", fmt.Errorf("md_video.model_navigation %q is not one of %s", navigation, strings.Join(models.ModelNavigationLayouts, ", "))
	}
	return layout, nil
}

// mdVideoModelNavigation mirrors MDVideoPlugin's configured navigation for
// standalone renders, which have no post frontmatter. It reports the same
// configuration errors as the build.
func mdVideoModelNavigation(config *models.Config) (string, error) {
	if config != nil && config.Extra != nil {
		if mdVideoConfig, ok := config.Extra["md_video"].(map[string]interface{}); ok {
			if raw, present := mdVideoConfig["model_navigation"]; present {
				return parseModelNavigation(raw)
			}
		}
	}
	return models.ModelNavigationAuto, nil
}

// modelWidgetOptions carries per-render settings for 3D model widgets.
type modelWidgetOptions struct {
	navigation     string
	trustedDomains []string
	customTrust    bool
	// localModel inspects a direct model URL at build time. It returns a
	// poster URL (or "") and whether the model must stay an ordinary image.
	localModel func(modelURL, format string) (posterURL string, skip bool)
}

// modelPreview describes one model widget.
type modelPreview struct {
	format    string
	modelURL  string
	posterURL string
	source    string
}

// replaceDropperSTLImages turns trusted Dropper STL images into lightweight
// posters that load an interactive browser viewer when selected.
func replaceDropperSTLImages(articleHTML string, trustedDomains ...[]string) string {
	options := modelWidgetOptions{}
	if len(trustedDomains) > 0 {
		options.trustedDomains = trustedDomains[0]
		options.customTrust = true
	}
	return replaceModelImages(articleHTML, options)
}

// replaceModelImages converts model images to viewer widgets with options.
func replaceModelImages(articleHTML string, options modelWidgetOptions) string {
	if !strings.Contains(articleHTML, "<img") {
		return articleHTML
	}
	if options.navigation == "" {
		options.navigation = models.ModelNavigationAuto
	}
	dropperPreview := dropperSTLPreviewURLs
	if options.customTrust {
		domains := options.trustedDomains
		dropperPreview = func(raw string) (string, string, bool) {
			return dropperSTLPreviewURLsWithTrust(raw, func(candidate string) bool {
				return templates.IsTrustedMediaURLForDomains(candidate, domains)
			})
		}
	}
	// Keep Dropper-specific poster derivation separate from generic model URLs.
	previewURLs := func(raw string) (modelPreview, bool) {
		if poster, model, ok := dropperPreview(raw); ok {
			return modelPreview{format: modelURLFormat(model), modelURL: model, posterURL: poster, source: modelSourceDropper}, true
		}
		model, ok := directModelURL(raw)
		if !ok {
			return modelPreview{}, false
		}
		preview := modelPreview{format: modelURLFormat(model), modelURL: model, source: modelSourceDirect}
		if options.localModel != nil {
			poster, skip := options.localModel(model, preview.format)
			if skip {
				return modelPreview{}, false
			}
			preview.posterURL = poster
		}
		return preview, true
	}
	articleHTML = linkedSTLImageRegex.ReplaceAllStringFunc(articleHTML, func(match string) string {
		parts := linkedSTLImageRegex.FindStringSubmatch(match)
		if len(parts) != 3 {
			return match
		}
		image := parts[2]
		srcMatch := srcAttrRegex.FindStringSubmatch(image)
		if len(srcMatch) < 2 {
			return match
		}
		preview, ok := previewURLs(html.UnescapeString(srcMatch[1]))
		if !ok {
			return match
		}
		alt := ""
		if altMatch := altAttrRegex.FindStringSubmatch(image); len(altMatch) >= 2 {
			alt = html.UnescapeString(altMatch[1])
		}
		poster := html.EscapeString(alt)
		if preview.posterURL != "" {
			poster = dropperSTLPosterImage(preview.posterURL, alt)
		} else if poster == "" {
			poster = "3D model"
		}
		if strings.Contains(parts[1], `glightbox-link`) {
			return modelWidgetHTML(preview, alt, options.navigation, false)
		}
		// The authored link keeps the poster; the widget below it has none.
		linked := preview
		linked.posterURL = ""
		return `<span class="md-3d-model-linked"><a` + parts[1] + `>` + poster + `</a>` + modelWidgetHTML(linked, alt, options.navigation, true) + `</span>`
	})

	return imgTagRegex.ReplaceAllStringFunc(articleHTML, func(match string) string {
		srcMatch := srcAttrRegex.FindStringSubmatch(match)
		if len(srcMatch) < 2 {
			return match
		}
		source := html.UnescapeString(srcMatch[1])
		preview, ok := previewURLs(source)
		if !ok {
			return match
		}

		alt := ""
		if altMatch := altAttrRegex.FindStringSubmatch(match); len(altMatch) >= 2 {
			alt = html.UnescapeString(altMatch[1])
		}
		return modelWidgetHTML(preview, alt, options.navigation, false)
	})
}

// mdVideoEnabled mirrors MDVideoPlugin's default-on setting for standalone
// renders such as the editor preview.
func mdVideoEnabled(config *models.Config) bool {
	if config == nil || config.Extra == nil {
		return true
	}
	mdVideoConfig, ok := config.Extra["md_video"].(map[string]interface{})
	if !ok {
		return true
	}
	enabled, ok := mdVideoConfig["enabled"].(bool)
	return !ok || enabled
}

func dropperSTLPosterImage(posterURL, alt string) string {
	return `<img src="` + html.EscapeString(posterURL) + `" alt="` + html.EscapeString(alt) + `" width="` + strconv.Itoa(dropperSTLPosterWidth) + `" height="` + strconv.Itoa(dropperSTLPosterHeight) + `" loading="lazy" decoding="async">`
}

func dropperSTLViewCubeHTML() string {
	return `<div class="md-3d-model-view-cube" role="group" aria-label="View cube. Click a face or corner to snap the camera."><div class="md-3d-model-cube" data-markata-view-cube>` +
		`<button type="button" class="face front" data-markata-camera-view="front" aria-pressed="false" aria-label="Front view">FRONT</button>` +
		`<button type="button" class="face back" data-markata-camera-view="back" aria-pressed="false" aria-label="Back view">BACK</button>` +
		`<button type="button" class="face right" data-markata-camera-view="right" aria-pressed="false" aria-label="Right view">RIGHT</button>` +
		`<button type="button" class="face left" data-markata-camera-view="left" aria-pressed="false" aria-label="Left view">LEFT</button>` +
		`<button type="button" class="face top" data-markata-camera-view="top" aria-pressed="false" aria-label="Top view">TOP</button>` +
		`<button type="button" class="face bottom" data-markata-camera-view="bottom" aria-pressed="false" aria-label="Bottom view">BOTTOM</button>` +
		`<button type="button" class="corner corner-front-left-top" data-markata-camera-view="iso-front-left-top" aria-pressed="false" aria-label="Isometric front left top view"></button>` +
		`<button type="button" class="corner corner-front-right-top" data-markata-camera-view="iso-front-right-top" aria-pressed="false" aria-label="Isometric front right top view"></button>` +
		`<button type="button" class="corner corner-back-left-top" data-markata-camera-view="iso-back-left-top" aria-pressed="false" aria-label="Isometric back left top view"></button>` +
		`<button type="button" class="corner corner-back-right-top" data-markata-camera-view="iso-back-right-top" aria-pressed="false" aria-label="Isometric back right top view"></button>` +
		`<button type="button" class="corner corner-front-left-bottom" data-markata-camera-view="iso-front-left-bottom" aria-pressed="false" aria-label="Isometric front left bottom view"></button>` +
		`<button type="button" class="corner corner-front-right-bottom" data-markata-camera-view="iso-front-right-bottom" aria-pressed="false" aria-label="Isometric front right bottom view"></button>` +
		`<button type="button" class="corner corner-back-left-bottom" data-markata-camera-view="iso-back-left-bottom" aria-pressed="false" aria-label="Isometric back left bottom view"></button>` +
		`<button type="button" class="corner corner-back-right-bottom" data-markata-camera-view="iso-back-right-bottom" aria-pressed="false" aria-label="Isometric back right bottom view"></button>` +
		`</div></div>`
}

// modelNavigationOptions lists the reader-selectable layouts in menu order.
const modelNavigationOptions = `<option value="auto">Auto (detect)</option>` +
	`<option value="slicer">Slicer (Prusa, Bambu, Orca)</option>` +
	`<option value="trackpad">Trackpad / Touch</option>` +
	`<option value="solidworks">SolidWorks</option>` +
	`<option value="fusion">Fusion</option>` +
	`<option value="onshape">Onshape</option>` +
	`<option value="blender">Blender</option>` +
	`<option value="tinkercad">Tinkercad</option>` +
	`<option value="three">Web / Three.js</option>`

const modelBadgeIcon = `<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><path d="m12 3 8 4.5v9L12 21l-8-4.5v-9z"/><path d="m4 7.5 8 4.5 8-4.5M12 12v9"/></svg>`

// modelWidgetHTML renders the click-to-load viewer for one model. A linked
// widget omits its own fallback and download links because the authored link
// remains the only link.
func modelWidgetHTML(preview modelPreview, alt, navigation string, linked bool) string {
	accessibleLabel := "Load interactive 3D view"
	if alt != "" {
		accessibleLabel += " of " + alt
	}
	poster := ""
	if preview.posterURL != "" {
		poster = dropperSTLPosterImage(preview.posterURL, alt)
	}
	format := preview.format
	if format == "" {
		format = modelFormatSTL
	}
	modelSource := modelSourceDirect
	if preview.source == modelSourceDropper {
		modelSource = modelSourceDropper
	}
	label := strings.ToUpper(format)
	// The legacy STL marker stays for older templates and standalone consumers.
	legacyMarker := ""
	if format == modelFormatSTL {
		legacyMarker = ` data-markata-stl-model`
	}
	if layout, ok := models.NormalizeModelNavigation(navigation); ok {
		navigation = layout
	} else {
		navigation = models.ModelNavigationAuto
	}
	escapedURL := html.EscapeString(preview.modelURL)
	// Readers without JavaScript get the file. A linked image keeps its
	// authored destination as the only link instead.
	fallback, download := "", ""
	if !linked {
		fallback = `<noscript><a href="` + escapedURL + `">Open original 3D model</a></noscript>`
		download = `<a class="md-3d-model-download" href="` + escapedURL + `" download>Download ` + label + `</a>`
	}
	modelLabel := "Interactive 3D model"
	if alt != "" {
		modelLabel += " of " + alt
	}
	return `<div class="md-3d-model"` + legacyMarker + ` data-markata-model data-model-format="` + format + `" data-model-source="` + modelSource + `" data-model-url="` + escapedURL + `" data-model-navigation="` + navigation + `">` +
		`<button class="md-3d-model-trigger" type="button" aria-expanded="false" aria-label="` + html.EscapeString(accessibleLabel) + `">` + poster +
		`<span class="md-3d-model-badge" aria-hidden="true">` + modelBadgeIcon + `<span>3D &middot; ` + label + `</span><span data-markata-model-size></span></span>` +
		`<span class="md-3d-model-trigger-label">Load interactive 3D view</span></button>` +
		fallback +
		`<div class="md-3d-model-viewer" hidden><div class="md-3d-model-stage"><div class="md-3d-model-canvas" role="group" tabindex="0" aria-label="` + html.EscapeString(modelLabel+". Use the selected mouse layout to orbit, pan, and zoom. Click a view cube face or corner to snap. Use arrow keys to rotate, Shift plus arrow keys to pan, F to fit, plus and minus to zoom, 0 through 6 to snap views, Escape to release the viewer, and question mark for help.") + `"></div>` + dropperSTLViewCubeHTML() + `<div class="md-3d-model-actions" role="group" aria-label="Viewport actions"><button class="md-3d-model-home" type="button" data-markata-camera-view="iso" aria-label="Home view" title="Home view"><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3 10 9-7 9 7v10h-6v-7H9v7H3z"/></svg><span>Home</span></button><button class="md-3d-model-fit" type="button" aria-label="Fit view" title="Fit view" disabled><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 3H3v6m12-6h6v6M3 15v6h6m6 0h6v-6M9 9h6v6H9z"/></svg><span>Fit</span></button><button class="md-3d-model-fullscreen" type="button" aria-label="Full screen" title="Full screen" aria-pressed="false"><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 3H3v5m13-5h5v5M3 16v5h5m8 0h5v-5"/></svg><span>Full screen</span></button><button class="md-3d-model-close" type="button" aria-label="Close 3D view" title="Close 3D view"><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18"/></svg><span>Close</span></button></div></div>` +
		`<div class="md-3d-model-toolbar"><div class="md-3d-model-navigation" role="group" aria-label="Mouse navigation layout"><label class="md-3d-model-nav-picker"><span>Navigation</span><select data-markata-nav-layout aria-label="Mouse navigation layout">` + modelNavigationOptions + `</select></label></div>` + download + `<details class="md-3d-model-help"><summary aria-label="Navigation help">Help</summary><div class="md-3d-model-bindings" data-markata-nav-bindings role="list" aria-label="Mouse navigation shortcuts"></div><p>Hold the selected mouse chord and drag to orbit, pan, or zoom. Keyboard: arrows rotate, Shift+arrows pan, +/− zoom, 0–6 standard views, F fits, Esc releases the viewer so the page scrolls, ? opens this help. Until you click or tap the viewer, the wheel scrolls the page; Ctrl+scroll zooms. Keyboard focus enables the keys only.</p></details></div><p class="md-3d-model-status" role="status" aria-live="polite"></p></div></div>`
}

// directModelURL recognizes ordinary published model assets. It does not read
// local files, invent posters, or contact remote servers during rendering.
// Relative paths retain normal browser URL semantics, including site subpaths.
func directModelURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || strings.ContainsAny(raw, "\\\r\n\t") || strings.HasPrefix(raw, "//") {
		return "", false
	}
	if u.IsAbs() {
		if (u.Scheme != schemeHTTPS && u.Scheme != schemeHTTP) || u.Host == "" {
			return "", false
		}
	} else if u.Host != "" {
		return "", false
	}
	if modelPreviewFormat(u.Path) == "" {
		return "", false
	}
	return u.String(), true
}

// dropperSTLPreviewURLs returns the Dropper poster and source URLs for an
// absolute, trusted Dropper /file/ URL of an enabled model format.
func dropperSTLPreviewURLs(raw string) (posterURL, modelURL string, ok bool) {
	return dropperSTLPreviewURLsWithTrust(raw, templates.IsTrustedMediaURL)
}

func dropperSTLPreviewURLsWithTrust(raw string, isTrustedMediaURL func(string) bool) (posterURL, modelURL string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !u.IsAbs() || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || !isTrustedMediaURL(raw) {
		return "", "", false
	}
	path := u.Path
	fileRoute := strings.LastIndex(path, "/file/")
	if fileRoute < 0 {
		return "", "", false
	}
	filename := strings.TrimPrefix(path[fileRoute+len("/file/"):], "/")
	if filename == "" || modelPreviewFormat(filename) == "" {
		return "", "", false
	}

	query := u.Query()
	for _, key := range dropperSTLTransformQueryKeys {
		query.Del(key)
	}
	posterURLParts := *u
	posterURLParts.Path = path[:fileRoute] + "/fmt" + path[fileRoute:] + ".webp"
	posterQuery := query
	posterQuery.Set("width", strconv.Itoa(dropperSTLPosterWidth))
	posterQuery.Set("height", strconv.Itoa(dropperSTLPosterHeight))
	posterURLParts.RawQuery = posterQuery.Encode()

	modelURLParts := *u
	modelQuery := u.Query()
	for _, key := range dropperSTLTransformQueryKeys {
		modelQuery.Del(key)
	}
	modelURLParts.RawQuery = modelQuery.Encode()
	return posterURLParts.String(), modelURLParts.String(), true
}

func (p *MDVideoPlugin) normalizeVideoTag(post *models.Post, tag, block string) string {
	if videoAutoplayAttrRegex.MatchString(tag) {
		tag = videoAutoplayAttrRegex.ReplaceAllString(tag, "")
		tag = strings.TrimSuffix(tag, ">") + ` data-authored-autoplay="true">`
	}

	preload := p.config.Preload
	if strings.Contains(tag, `data-authored-autoplay="true"`) {
		preload = mdVideoPreloadNone
	}
	if preload != mdVideoPreloadNone && preload != "metadata" && preload != "auto" {
		preload = mdVideoPreloadNone
	}
	tag = videoPreloadAttrRegex.ReplaceAllString(tag, "")
	tag = strings.TrimSuffix(tag, ">") + ` preload="` + preload + `">`
	if !videoPosterAttrRegex.MatchString(tag) {
		source := videoSourceRegex.FindStringSubmatch(block)
		if len(source) == 0 {
			openTag := strings.SplitN(tag, ">", 2)[0]
			source = videoSrcRegex.FindStringSubmatch(openTag)
		}
		if len(source) > 0 {
			mediaURL := source[1]
			if mediaURL == "" && len(source) > 2 {
				mediaURL = source[2]
			}
			if poster := templates.PosterURLFromMap(templates.GetPostMap(post), html.UnescapeString(mediaURL)); poster != "" {
				poster = templates.WithSize(poster, 1200, 675)
				if !videoGeometryAttrRegex.MatchString(tag) {
					tag = strings.TrimSuffix(tag, ">") + ` style="aspect-ratio:16/9">`
				}
				tag = strings.TrimSuffix(tag, ">") + ` poster="` + html.EscapeString(poster) + `">`
			}
		}
	}
	return tag
}

// isVideoURL checks if a URL ends with a recognized video extension.
// It handles URLs with query parameters.
func (p *MDVideoPlugin) isVideoURL(url string) bool {
	urlLower := videoExtension(url)
	for _, ext := range p.config.VideoExtensions {
		if strings.EqualFold(urlLower, ext) {
			return true
		}
	}
	return false
}

// getVideoMIMEType returns the MIME type for a video URL based on extension.
func (p *MDVideoPlugin) getVideoMIMEType(url string) string {
	if mimeType := templates.VideoMIMEType(url); mimeType != "" {
		return mimeType
	}
	return "video/mp4" // Default fallback
}

func videoExtension(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return strings.ToLower(filepath.Ext(raw))
	}
	return strings.ToLower(filepath.Ext(u.Path))
}

// buildVideoTag constructs the HTML video element.
func (p *MDVideoPlugin) buildVideoTag(post *models.Post, src, alt string) string {
	var attrs []string

	// Add boolean attributes (order matters for consistency)
	if p.config.Autoplay {
		attrs = append(attrs, `data-authored-autoplay="true"`)
	}
	if p.config.Loop {
		attrs = append(attrs, "loop")
	}
	if p.config.Muted {
		attrs = append(attrs, "muted")
	}
	if p.config.Playsinline {
		attrs = append(attrs, "playsinline")
	}
	if p.config.Controls {
		attrs = append(attrs, "controls")
	}

	// Add preload attribute if not empty
	if p.config.Autoplay {
		attrs = append(attrs, `preload="none"`)
	} else if p.config.Preload != "" {
		attrs = append(attrs, `preload="`+p.config.Preload+`"`)
	}

	// Add class if configured
	if p.config.VideoClass != "" {
		attrs = append(attrs, `class="`+p.config.VideoClass+`"`)
	}

	// Markdown images are centered when they are standalone block media. Preserve
	// that layout when md_video replaces the image with a video, including when a
	// Dropper query parameter gives the video a narrower intrinsic width.
	style := "margin-inline:auto"

	if poster := templates.PosterURLFromMap(templates.GetPostMap(post), src); poster != "" {
		poster = templates.WithSize(poster, 1200, 675)
		style += ";aspect-ratio:16/9"
		attrs = append(attrs, `poster="`+poster+`"`)
	}

	attrs = append(attrs, `style="`+style+`"`)

	// Build the opening tag
	attrStr := ""
	if len(attrs) > 0 {
		attrStr = " " + strings.Join(attrs, " ")
	}

	// Get MIME type for the source
	mimeType := p.getVideoMIMEType(src)

	// Build the video element
	var sb strings.Builder
	sb.WriteString("<video")
	sb.WriteString(attrStr)
	sb.WriteString(">")
	sb.WriteString(`<source src="`)
	sb.WriteString(src)
	sb.WriteString(`" type="`)
	sb.WriteString(mimeType)
	sb.WriteString(`">`)

	// Add fallback text (use alt if provided, otherwise generic message)
	if alt != "" {
		sb.WriteString(alt)
	} else {
		sb.WriteString("Your browser does not support the video tag.")
	}

	sb.WriteString("</video>")
	return sb.String()
}

// SetConfig sets the md_video configuration directly.
// This is useful for testing or programmatic configuration.
func (p *MDVideoPlugin) SetConfig(config models.MDVideoConfig) {
	p.config = config
}

// Config returns the current md_video configuration.
func (p *MDVideoPlugin) Config() models.MDVideoConfig {
	return p.config
}

// Ensure MDVideoPlugin implements the required interfaces.
var (
	_ lifecycle.Plugin          = (*MDVideoPlugin)(nil)
	_ lifecycle.ConfigurePlugin = (*MDVideoPlugin)(nil)
	_ lifecycle.RenderPlugin    = (*MDVideoPlugin)(nil)
	_ lifecycle.WritePlugin     = (*MDVideoPlugin)(nil)
	_ lifecycle.PriorityPlugin  = (*MDVideoPlugin)(nil)
)
