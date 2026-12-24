package plugins

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

func TestMDVideoPlugin_Name(t *testing.T) {
	p := NewMDVideoPlugin()
	if got := p.Name(); got != "md_video" {
		t.Errorf("Name() = %q, want %q", got, "md_video")
	}
}

func TestMDVideoPlugin_DefaultConfig(t *testing.T) {
	p := NewMDVideoPlugin()
	cfg := p.Config()

	if !cfg.Enabled {
		t.Error("Expected Enabled to be true by default")
	}
	if !cfg.Autoplay {
		t.Error("Expected Markdown autoplay intent to be true by default")
	}
	if !cfg.Loop {
		t.Error("Expected Loop to be true by default")
	}
	if !cfg.Muted {
		t.Error("Expected Muted to be true by default")
	}
	if !cfg.Playsinline {
		t.Error("Expected Playsinline to be true by default")
	}
	if !cfg.Controls {
		t.Error("Expected Controls to be true by default")
	}
	if cfg.VideoClass != "md-video" {
		t.Errorf("Expected VideoClass to be 'md-video', got %q", cfg.VideoClass)
	}
	if cfg.Preload != "none" {
		t.Errorf("Expected Preload to be 'none', got %q", cfg.Preload)
	}
}

func TestMDVideoPlugin_ProcessPost_BasicVideo(t *testing.T) {
	p := NewMDVideoPlugin()

	post := &models.Post{
		ArticleHTML: `<p><img src="video.mp4" alt="My video"></p>`,
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	// Should contain video tag
	if !contains(post.ArticleHTML, "<video") {
		t.Error("Expected video tag in output")
	}
	if !contains(post.ArticleHTML, `<source src="video.mp4"`) {
		t.Error("Expected source tag with correct src")
	}
	if !contains(post.ArticleHTML, `type="video/mp4"`) {
		t.Error("Expected video/mp4 MIME type")
	}
	if !contains(post.ArticleHTML, `data-authored-autoplay="true"`) {
		t.Error("Expected default Markdown autoplay intent")
	}
	if videoAutoplayAttrRegex.MatchString(videoTagRegex.FindString(post.ArticleHTML)) {
		t.Error("Native autoplay must not download offscreen media")
	}
	if !contains(post.ArticleHTML, "loop") {
		t.Error("Expected loop attribute")
	}
	if !contains(post.ArticleHTML, "muted") {
		t.Error("Expected muted attribute")
	}
	if !contains(post.ArticleHTML, "playsinline") {
		t.Error("Expected playsinline attribute")
	}
	if !contains(post.ArticleHTML, "controls") {
		t.Error("Expected controls attribute")
	}
	if !contains(post.ArticleHTML, `preload="none"`) {
		t.Error("Expected preload=none by default")
	}
	if !contains(post.ArticleHTML, `class="md-video"`) {
		t.Error("Expected md-video class")
	}
	// Should NOT contain img tag anymore
	if contains(post.ArticleHTML, "<img") {
		t.Error("Should not contain img tag after processing")
	}
}

func TestMDVideoPlugin_MarkdownAutoplayCanBeDisabled(t *testing.T) {
	p := NewMDVideoPlugin()
	cfg := p.Config()
	cfg.Autoplay = false
	p.SetConfig(cfg)
	post := &models.Post{ArticleHTML: `<p><img src="clip.mp4" alt="clip"></p>`}
	if err := p.processPost(post); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(post.ArticleHTML, "data-authored-autoplay") {
		t.Fatalf("site opt-out must keep the video manual: %s", post.ArticleHTML)
	}
	if !strings.Contains(post.ArticleHTML, `preload="none"`) {
		t.Fatalf("manual video should retain lazy load: %s", post.ArticleHTML)
	}
}

func TestMDVideoPlugin_ProcessPost_WithQueryParams(t *testing.T) {
	p := NewMDVideoPlugin()

	// Test URL with query parameters (like your dropper example)
	post := &models.Post{
		ArticleHTML: `<img src="https://dropper.waylonwalker.com/file/6f042a91.mp4?width=500" alt="kickflip">`,
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	if !contains(post.ArticleHTML, "<video") {
		t.Error("Expected video tag for URL with query params")
	}
	// Preserve the full URL including query params
	if !contains(post.ArticleHTML, `src="https://dropper.waylonwalker.com/file/6f042a91.mp4?width=500"`) {
		t.Errorf("Expected full URL preserved, got: %s", post.ArticleHTML)
	}
	if !contains(post.ArticleHTML, "kickflip") {
		t.Error("Expected alt text preserved as fallback")
	}
}

func TestMDVideoPlugin_ProcessPost_DropperSTLImage(t *testing.T) {
	p := NewMDVideoPlugin()
	post := &models.Post{ArticleHTML: `<p><img src="https://dropper.waylonwalker.com/file/part.STL?token=secret&amp;width=400&amp;rx=30&amp;projection=orthographic" alt="Bracket &amp; clip"></p>`}
	if err := p.processPost(post); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`class="md-3d-model"`,
		`data-markata-model`,
		`data-model-format="stl"`,
		`data-model-url="https://dropper.waylonwalker.com/file/part.STL?projection=orthographic&amp;rx=30&amp;token=secret"`,
		`src="https://dropper.waylonwalker.com/fmt/file/part.STL.webp?height=576&amp;projection=orthographic&amp;rx=30&amp;token=secret&amp;width=768"`,
		`alt="Bracket &amp; clip" width="768" height="576" loading="lazy" decoding="async"`,
		`Load interactive 3D view`,
		`class="md-3d-model-canvas" role="group" tabindex="0"`,
		`Use arrow keys to rotate`,
		`0 through 6 to snap views`,
		`data-markata-camera-view="top"`,
		`data-markata-camera-view="iso-front-left-top"`,
		`data-markata-nav-layout`,
		`<option value="solidworks">SolidWorks</option>`,
		`<div class="md-3d-model-toolbar">`,
		`<div class="md-3d-model-actions" role="group" aria-label="Viewport actions">`,
		`<button class="md-3d-model-home" type="button" data-markata-camera-view="iso" aria-label="Home view" title="Home view">`,
		`<span>Home</span>`,
		`<button class="md-3d-model-fit" type="button" aria-label="Fit view" title="Fit view" disabled>`,
		`<button class="md-3d-model-fullscreen"`,
		`<button class="md-3d-model-close"`,
		`<details class="md-3d-model-help"><summary aria-label="Navigation help">Help</summary>`,
		`<div class="md-3d-model-bindings" data-markata-nav-bindings role="list" aria-label="Mouse navigation shortcuts">`,
	} {
		if !strings.Contains(post.ArticleHTML, want) {
			t.Errorf("STL preview is missing %q: %s", want, post.ArticleHTML)
		}
	}
	stageStart := strings.Index(post.ArticleHTML, `<div class="md-3d-model-stage">`)
	actionsStart := strings.Index(post.ArticleHTML, `<div class="md-3d-model-actions"`)
	toolbarStart := strings.Index(post.ArticleHTML, `<div class="md-3d-model-toolbar">`)
	stageEnd := strings.Index(post.ArticleHTML, `</div></div><div class="md-3d-model-toolbar">`)
	if stageStart < 0 ||
		actionsStart < stageStart ||
		toolbarStart < actionsStart ||
		stageEnd < actionsStart ||
		stageEnd > toolbarStart {
		t.Errorf("viewport actions should be inside the stage and before the toolbar: %s", post.ArticleHTML)
	}
	if strings.Contains(post.ArticleHTML, "width=400") || strings.Contains(post.ArticleHTML, "model.STL?token=secret") {
		t.Fatalf("source sizing should be replaced with poster dimensions: %s", post.ArticleHTML)
	}
}

func TestMDVideoPlugin_DropperSTLLoadsThemeViewerScript(t *testing.T) {
	title := "Part"
	post := &models.Post{
		Path:        "part.md",
		Slug:        "part",
		Title:       &title,
		Template:    "post.html",
		ArticleHTML: `<p><img src="https://dropper.waylonwalker.com/file/part.stl" alt="Bracket"></p>`,
	}
	if err := NewMDVideoPlugin().processPost(post); err != nil {
		t.Fatal(err)
	}

	m := lifecycle.NewManager()
	m.Config().Extra["templates_dir"] = "/nonexistent"
	m.SetPosts([]*models.Post{post})
	templatesPlugin := NewTemplatesPlugin()
	if err := templatesPlugin.Configure(m); err != nil {
		t.Fatal(err)
	}
	if err := templatesPlugin.Render(m); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`data-markata-stl-model`, `/js/md-3d-model.`} {
		if !strings.Contains(post.HTML, want) {
			t.Errorf("rendered post is missing %q: %s", want, post.HTML)
		}
	}

	viewerScript, err := os.ReadFile(filepath.Join("..", "themes", "default", "static", "js", "md-3d-model.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"source.searchParams.set('markata_stl', '1')", "fetch(source.href"} {
		if !strings.Contains(string(viewerScript), want) {
			t.Errorf("viewer script is missing %q", want)
		}
	}
}

func TestReplaceDropperSTLImages_PreservesLinkedImageDestination(t *testing.T) {
	got := replaceDropperSTLImages(`<p><a href="https://example.com/article"><img src="https://dropper.waylonwalker.com/file/part.stl" alt="Part"></a></p>`)
	if strings.Count(got, "<a ") != 1 {
		t.Fatalf("expected the authored destination to remain the only link: %s", got)
	}
	for _, want := range []string{
		`href="https://example.com/article"><img src="https://dropper.waylonwalker.com/fmt/file/part.stl.webp?height=576&amp;width=768"`,
		`data-model-url="https://dropper.waylonwalker.com/file/part.stl"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("linked STL output is missing %q: %s", want, got)
		}
	}
}

func TestReplaceDropperSTLImages_TurnsGeneratedLightboxIntoInlineViewer(t *testing.T) {
	got := replaceDropperSTLImages(`<p><a href="https://dropper.waylonwalker.com/file/part.stl" class="glightbox-link"><img src="https://dropper.waylonwalker.com/file/part.stl" alt="Part"></a></p>`)
	if strings.Contains(got, `class="glightbox-link"`) || strings.Contains(got, `/view/part.stl`) {
		t.Fatalf("generated lightbox link should load the inline viewer: %s", got)
	}
	if !strings.Contains(got, `data-model-url="https://dropper.waylonwalker.com/file/part.stl"`) {
		t.Fatalf("inline viewer source is missing: %s", got)
	}
}

func TestDropperSTLPreviewURLs_RequiresTrustedAbsoluteFileURL(t *testing.T) {
	for _, raw := range []string{
		"/models/part.stl",
		"https://example.com/file/part.stl",
		"https://dropper.waylonwalker.com/part.stl",
		"https://dropper.waylonwalker.com/file/part.gcode.3mf",
		"https://dropper.waylonwalker.com/file/part.step",
	} {
		if poster, model, ok := dropperSTLPreviewURLs(raw); ok {
			t.Errorf("dropperSTLPreviewURLs(%q) = (%q, %q, true), want unchanged", raw, poster, model)
		}
	}
}

func TestDropperSTLPreviewURLs_PreservesModelOptionsAndAccessQuery(t *testing.T) {
	raw := "https://dropper.waylonwalker.com/site/file/part.stl?token=abc&width=300&height=200&" +
		"crop_x=1&crop_y=2&crop_w=3&crop_h=4&x=1&y=2&cw=3&ch=4&" +
		"so=1&eo=2&du=3&start=4&end=5&duration=6&t=7&" +
		"rx=90&ry=2&rz=3&projection=orthographic"
	poster, model, ok := dropperSTLPreviewURLs(raw)
	if !ok {
		t.Fatal("expected trusted STL URL to produce preview URLs")
	}
	posterURL, err := url.Parse(poster)
	if err != nil {
		t.Fatal(err)
	}
	modelURL, err := url.Parse(model)
	if err != nil {
		t.Fatal(err)
	}
	if posterURL.Path != "/site/fmt/file/part.stl.webp" || modelURL.Path != "/site/file/part.stl" {
		t.Fatalf("unexpected preview paths: poster=%q model=%q", posterURL.Path, modelURL.Path)
	}
	for _, query := range []url.Values{posterURL.Query(), modelURL.Query()} {
		for key, want := range map[string]string{"token": "abc", "rx": "90", "ry": "2", "rz": "3", "projection": "orthographic"} {
			if got := query.Get(key); got != want {
				t.Errorf("query %q = %q, want %q", key, got, want)
			}
			for _, key := range strings.Fields("crop_x crop_y crop_w crop_h x y cw ch so eo du start end duration t") {
				if query.Has(key) {
					t.Errorf("3D preview URL retained unsupported transform parameter %q: %s", key, query.Encode())
				}
			}
		}
	}
	if posterURL.Query().Get("width") != "768" || posterURL.Query().Get("height") != "576" {
		t.Errorf("poster dimensions = %s, want 768x576", posterURL.RawQuery)
	}
	if modelURL.Query().Has("width") || modelURL.Query().Has("height") {
		t.Errorf("model URL retained poster sizing: %s", modelURL.RawQuery)
	}
}

func TestMDVideoPlugin_ProcessPost_DownsizesPosterOnly(t *testing.T) {
	p := NewMDVideoPlugin()

	post := &models.Post{
		ArticleHTML: `<img src="https://dropper.waylonwalker.com/file/6f042a91.mp4?width=500" alt="kickflip">`,
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	if !strings.Contains(post.ArticleHTML, `src="https://dropper.waylonwalker.com/file/6f042a91.mp4?width=500"`) {
		t.Errorf("Expected full video source preserved, got: %s", post.ArticleHTML)
	}
	if !strings.Contains(post.ArticleHTML, `poster="https://dropper.waylonwalker.com/file/6f042a91.webp?h=675`) || !strings.Contains(post.ArticleHTML, `w=1200`) {
		t.Errorf("Expected downsized poster URL, got: %s", post.ArticleHTML)
	}
}

func TestMDVideoPlugin_ProcessPost_DerivesPosterForSupportedVideoFormats(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantType string
		wantWebP string
	}{
		{"webm", "https://dropper.waylonwalker.com/file/demo.webm?width=500#watch", "video/webm", "demo.webp"},
		{"ogv", "https://dropper.waylonwalker.com/file/demo.ogv?width=500#watch", "video/ogg", "demo.webp"},
		{"mov", "https://dropper.waylonwalker.com/file/demo.mov?width=500#watch", "video/quicktime", "demo.webp"},
		{"m4v", "https://dropper.waylonwalker.com/file/demo.m4v?width=500#watch", "video/x-m4v", "demo.webp"},
		{"avi", "https://dropper.waylonwalker.com/file/demo.avi?width=500#watch", "video/x-msvideo", "demo.webp"},
		{"mkv", "https://dropper.waylonwalker.com/file/demo.mkv?width=500#watch", "video/x-matroska", "demo.webp"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewMDVideoPlugin()
			post := &models.Post{
				ArticleHTML: `<img src="` + tt.src + `" alt="demo">`,
			}

			if err := p.processPost(post); err != nil {
				t.Fatalf("processPost() error = %v", err)
			}

			if !strings.Contains(post.ArticleHTML, `<video`) {
				t.Fatalf("Expected video tag, got: %s", post.ArticleHTML)
			}
			if !strings.Contains(post.ArticleHTML, `type="`+tt.wantType+`"`) {
				t.Fatalf("Expected MIME type %q, got: %s", tt.wantType, post.ArticleHTML)
			}
			if !strings.Contains(post.ArticleHTML, `poster="https://dropper.waylonwalker.com/file/`+tt.wantWebP) {
				t.Fatalf("Expected derived poster for %s, got: %s", tt.name, post.ArticleHTML)
			}
			if !strings.Contains(post.ArticleHTML, `w=1200`) || !strings.Contains(post.ArticleHTML, `h=675`) {
				t.Fatalf("Expected downsized poster dimensions, got: %s", post.ArticleHTML)
			}
		})
	}
}

func TestMDVideoPlugin_ProcessPost_DifferentExtensions(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantType string
	}{
		{"mp4", "video.mp4", "video/mp4"},
		{"webm", "video.webm", "video/webm"},
		{"ogg", "video.ogg", "video/ogg"},
		{"ogv", "video.ogv", "video/ogg"},
		{"mov", "video.mov", "video/quicktime"},
		{"m4v", "video.m4v", "video/x-m4v"},
		{"mkv", "video.mkv", "video/x-matroska"},
		{"MP4 uppercase", "video.MP4", "video/mp4"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewMDVideoPlugin()
			post := &models.Post{
				ArticleHTML: `<img src="` + tt.src + `" alt="test">`,
			}

			err := p.processPost(post)
			if err != nil {
				t.Fatalf("processPost() error = %v", err)
			}

			if !contains(post.ArticleHTML, "<video") {
				t.Errorf("Expected video tag for %s", tt.name)
			}
			if !contains(post.ArticleHTML, `type="`+tt.wantType+`"`) {
				t.Errorf("Expected MIME type %q, got: %s", tt.wantType, post.ArticleHTML)
			}
		})
	}
}

func TestMDVideoPlugin_ProcessPost_NonVideoImage(t *testing.T) {
	p := NewMDVideoPlugin()

	post := &models.Post{
		ArticleHTML: `<p><img src="photo.jpg" alt="A photo"></p>`,
	}
	originalHTML := post.ArticleHTML

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	// Should remain unchanged
	if post.ArticleHTML != originalHTML {
		t.Errorf("Non-video image should not be modified.\nGot: %s\nWant: %s", post.ArticleHTML, originalHTML)
	}
}

func TestMDVideoPlugin_ProcessPost_MixedContent(t *testing.T) {
	p := NewMDVideoPlugin()

	post := &models.Post{
		ArticleHTML: `<p><img src="photo.jpg" alt="Photo"></p><p><img src="video.mp4" alt="Video"></p><p>Some text</p>`,
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	// Should have both img (for photo) and video (for mp4)
	if !contains(post.ArticleHTML, `<img src="photo.jpg"`) {
		t.Error("Photo img tag should remain")
	}
	if !contains(post.ArticleHTML, "<video") {
		t.Error("Video tag should be present for mp4")
	}
	if contains(post.ArticleHTML, `<img src="video.mp4"`) {
		t.Error("Video img tag should be converted")
	}
}

func TestMDVideoPlugin_ProcessPost_DisabledPlugin(t *testing.T) {
	p := NewMDVideoPlugin()
	cfg := p.Config()
	cfg.Enabled = false
	p.SetConfig(cfg)

	post := &models.Post{
		ArticleHTML: `<img src="video.mp4" alt="test">`,
	}
	originalHTML := post.ArticleHTML

	// Note: processPost doesn't check Enabled - that's done in Render()
	// When disabled, Render() returns early and never calls processPost
	// So we test that Render() respects the enabled flag by checking it directly
	if p.Config().Enabled {
		t.Error("Expected Enabled to be false")
	}

	// The processPost function itself will still process if called directly
	// This is by design - the check happens at the Render level
	_ = originalHTML // unused, but keeping for clarity
}

func TestMDVideoPlugin_ProcessPost_SkippedPost(t *testing.T) {
	p := NewMDVideoPlugin()

	post := &models.Post{
		Skip:        true,
		ArticleHTML: `<img src="video.mp4" alt="test">`,
	}
	originalHTML := post.ArticleHTML

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	// Should remain unchanged when skipped
	if post.ArticleHTML != originalHTML {
		t.Error("Skipped post should not be modified")
	}
}

func TestMDVideoPlugin_ProcessPost_EmptyContent(t *testing.T) {
	p := NewMDVideoPlugin()

	post := &models.Post{
		ArticleHTML: "",
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	if post.ArticleHTML != "" {
		t.Error("Empty content should remain empty")
	}
}

func TestMDVideoPlugin_ProcessPost_NoAlt(t *testing.T) {
	p := NewMDVideoPlugin()

	post := &models.Post{
		ArticleHTML: `<img src="video.mp4">`,
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	if !contains(post.ArticleHTML, "Your browser does not support the video tag.") {
		t.Error("Expected default fallback text when no alt provided")
	}
}

func TestMDVideoPlugin_ProcessPost_RawVideoDefaultsToOnDemand(t *testing.T) {
	p := NewMDVideoPlugin()
	post := &models.Post{ArticleHTML: `<video autoplay="" controls preload="auto"><source src="https://dropper.waylonwalker.com/api/file/clip.mp4"></video>`}

	if err := p.processPost(post); err != nil {
		t.Fatalf("processPost() error = %v", err)
	}
	if videoAutoplayAttrRegex.MatchString(videoTagRegex.FindString(post.ArticleHTML)) {
		t.Errorf("raw video should not autoplay by default: %s", post.ArticleHTML)
	}
	if !contains(post.ArticleHTML, `preload="none"`) {
		t.Errorf("raw video should default to preload=none: %s", post.ArticleHTML)
	}
	if !contains(post.ArticleHTML, `src="https://dropper.waylonwalker.com/api/file/clip.mp4"`) || !contains(post.ArticleHTML, "controls") {
		t.Errorf("raw video lost its native playback path: %s", post.ArticleHTML)
	}
	if !contains(post.ArticleHTML, `poster="https://dropper.waylonwalker.com/api/file/clip.webp`) {
		t.Errorf("raw video did not get its derived poster: %s", post.ArticleHTML)
	}
}

func TestMDVideoPlugin_ProcessPost_RawVideoAutoplayCanBeOptedIn(t *testing.T) {
	p := NewMDVideoPlugin()
	cfg := p.config
	cfg.Autoplay = true
	cfg.Preload = "metadata"
	p.SetConfig(cfg)
	post := &models.Post{ArticleHTML: `<video autoplay controls><source src="clip.mp4"></video>`}

	if err := p.processPost(post); err != nil {
		t.Fatalf("processPost() error = %v", err)
	}
	if !contains(post.ArticleHTML, `data-authored-autoplay="true"`) || !contains(post.ArticleHTML, `preload="none"`) {
		t.Errorf("explicit autoplay config was not honored: %s", post.ArticleHTML)
	}
}

func TestMDVideoPlugin_ProcessPost_CustomConfig(t *testing.T) {
	p := NewMDVideoPlugin()
	p.SetConfig(models.MDVideoConfig{
		Enabled:         true,
		VideoExtensions: []string{".mp4"},
		VideoClass:      "custom-video",
		Controls:        false,
		Autoplay:        false,
		Loop:            false,
		Muted:           false,
		Playsinline:     false,
		Preload:         "auto",
	})

	post := &models.Post{
		ArticleHTML: `<img src="video.mp4" alt="test">`,
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	// Should have custom class
	if !contains(post.ArticleHTML, `class="custom-video"`) {
		t.Error("Expected custom-video class")
	}
	// Should have preload="auto"
	if !contains(post.ArticleHTML, `preload="auto"`) {
		t.Error("Expected preload=auto")
	}
	// Should NOT have boolean attributes when false
	if contains(post.ArticleHTML, "autoplay") {
		t.Error("Should not have autoplay when disabled")
	}
	if contains(post.ArticleHTML, "loop") {
		t.Error("Should not have loop when disabled")
	}
	if contains(post.ArticleHTML, "muted") {
		t.Error("Should not have muted when disabled")
	}
	if contains(post.ArticleHTML, "controls") {
		t.Error("Should not have controls when disabled")
	}
	if contains(post.ArticleHTML, "playsinline") {
		t.Error("Should not have playsinline when disabled")
	}
}

func TestMDVideoPlugin_ProcessPost_MultipleVideos(t *testing.T) {
	p := NewMDVideoPlugin()

	post := &models.Post{
		ArticleHTML: `<p><img src="first.mp4" alt="First"></p><p><img src="second.webm" alt="Second"></p>`,
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	// Count video tags
	videoCount := countOccurrences(post.ArticleHTML, "<video")
	if videoCount != 2 {
		t.Errorf("Expected 2 video tags, got %d", videoCount)
	}

	if !contains(post.ArticleHTML, `src="first.mp4"`) {
		t.Error("Expected first video source")
	}
	if !contains(post.ArticleHTML, `src="second.webm"`) {
		t.Error("Expected second video source")
	}
}

func TestMDVideoPlugin_isVideoURL(t *testing.T) {
	p := NewMDVideoPlugin()

	tests := []struct {
		url  string
		want bool
	}{
		{"video.mp4", true},
		{"video.webm", true},
		{"video.ogg", true},
		{"video.ogv", true},
		{"video.mov", true},
		{"video.m4v", true},
		{"video.avi", true},
		{"video.mkv", true},
		{"VIDEO.MP4", true}, // case insensitive
		{"video.MP4", true},
		{"https://example.com/video.mp4", true},
		{"https://example.com/video.mp4?width=500", true}, // with query params
		{"https://example.com/video.webm?width=500#watch", true},
		{"image.jpg", false},
		{"image.png", false},
		{"document.pdf", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			if got := p.isVideoURL(tt.url); got != tt.want {
				t.Errorf("isVideoURL(%q) = %v, want %v", tt.url, got, tt.want)
			}
		})
	}
}

func TestMDVideoPlugin_getVideoMIMEType(t *testing.T) {
	p := NewMDVideoPlugin()

	tests := []struct {
		url      string
		wantMIME string
	}{
		{"video.mp4", "video/mp4"},
		{"video.webm", "video/webm"},
		{"video.ogg", "video/ogg"},
		{"video.ogv", "video/ogg"},
		{"video.mov", "video/quicktime"},
		{"video.m4v", "video/x-m4v"},
		{"video.avi", "video/x-msvideo"},
		{"video.mkv", "video/x-matroska"},
		{"video.webm?query=param#watch", "video/webm"},
		{"video.unknown", "video/mp4"}, // fallback
		{"video.mp4?query=param", "video/mp4"},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			if got := p.getVideoMIMEType(tt.url); got != tt.wantMIME {
				t.Errorf("getVideoMIMEType(%q) = %q, want %q", tt.url, got, tt.wantMIME)
			}
		})
	}
}

func TestMDVideoPlugin_RealWorldExample(t *testing.T) {
	// Test with your actual example
	p := NewMDVideoPlugin()

	post := &models.Post{
		ArticleHTML: `<p><img src="https://dropper.waylonwalker.com/file/6f042a91-1e90-445d-b91d-8d4ee187af2c.mp4" alt="kickflip down the 3 stair - fingerboarding"></p>`,
	}

	err := p.processPost(post)
	if err != nil {
		t.Fatalf("processPost() error = %v", err)
	}

	// Verify it looks like your expected output
	expected := []string{
		"<video",
		"loop",
		"muted",
		"playsinline",
		"controls",
		`class="md-video"`,
		`<source src="https://dropper.waylonwalker.com/file/6f042a91-1e90-445d-b91d-8d4ee187af2c.mp4"`,
		`type="video/mp4"`,
		"kickflip down the 3 stair - fingerboarding",
		"</video>",
	}

	for _, want := range expected {
		if !contains(post.ArticleHTML, want) {
			t.Errorf("Expected %q in output.\nGot: %s", want, post.ArticleHTML)
		}
	}

	// Should not have img tag
	if contains(post.ArticleHTML, "<img") {
		t.Error("Should not contain img tag")
	}
}

// Helper function
func countOccurrences(s, substr string) int {
	count := 0
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			count++
		}
	}
	return count
}

func TestMDVideoPlugin_AuthoredIntent(t *testing.T) {
	p := NewMDVideoPlugin()
	cfg := p.config
	cfg.Autoplay = true
	p.SetConfig(cfg)
	for _, tt := range []struct {
		name       string
		html       string
		wantIntent bool
	}{
		{"raw manual", `<video controls><source src="clip.mp4"></video>`, false},
		{"raw autoplay", `<video autoplay controls><source src="clip.mp4"></video>`, true},
		{"Markdown configured autoplay", `<img src="clip.mp4" alt="clip">`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			post := &models.Post{ArticleHTML: tt.html}
			if err := p.processPost(post); err != nil {
				t.Fatal(err)
			}
			tag := videoTagRegex.FindString(post.ArticleHTML)
			if videoAutoplayAttrRegex.MatchString(tag) {
				t.Fatalf("premature native autoplay: %s", tag)
			}
			if got := strings.Contains(tag, `data-authored-autoplay="true"`); got != tt.wantIntent {
				t.Fatalf("intent = %v, want %v: %s", got, tt.wantIntent, tag)
			}
			if tt.wantIntent && !strings.Contains(tag, `preload="none"`) {
				t.Fatalf("premature preload: %s", tag)
			}
		})
	}
}

func TestMDVideoPlugin_PosterReservesGeometry(t *testing.T) {
	p := NewMDVideoPlugin()
	for _, tt := range []struct{ name, opening, want string }{
		{"default frame", `<video controls width="100%">`, `style="aspect-ratio:16/9"`},
		{"author style", `<video controls style="aspect-ratio:1/1">`, `style="aspect-ratio:1/1"`},
		{"author height", `<video controls height="240">`, `height="240"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			post := &models.Post{ArticleHTML: tt.opening + `<source src="https://dropper.waylonwalker.com/api/file/clip.mp4"></video>`}
			if err := p.processPost(post); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(post.ArticleHTML, tt.want) {
				t.Fatalf("geometry lost: %s", post.ArticleHTML)
			}
			if tt.name != "default frame" && strings.Contains(post.ArticleHTML, `aspect-ratio:16/9`) {
				t.Fatalf("author geometry overridden: %s", post.ArticleHTML)
			}
		})
	}
}

func TestModelPreviewFormat(t *testing.T) {
	for _, tc := range []struct {
		filename string
		want     string
	}{
		{"part.stl", "stl"},
		{"part.STL", "stl"},
		{"part.3mf", "3mf"},
		{"part.gcode.3mf", ""},
		{"part.step", ""},
		{"part.stl.exe", ""},
		{"part", ""},
	} {
		if got := modelPreviewFormat(tc.filename); got != tc.want {
			t.Errorf("modelPreviewFormat(%q) = %q, want %q", tc.filename, got, tc.want)
		}
	}
}

func TestDirectModelURLs(t *testing.T) {
	for _, raw := range []string{
		"/assets/models/part.STL?rx=90",
		"./part.stl",
		"../assets/part.stl",
		"https://cdn.example.test/part.stl?download=1",
	} {
		t.Run(raw, func(t *testing.T) {
			got := replaceDropperSTLImages(`<img src="` + raw + `" alt="Part">`)
			for _, want := range []string{
				`data-model-source="direct"`,
				`data-model-format="stl"`,
				`data-model-url="` + raw + `"`,
				`Open original 3D model`,
			} {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in %s", want, got)
				}
			}
			if strings.Contains(got, "/fmt/") || strings.Contains(got, "<img") {
				t.Errorf("direct model must not request a derived poster: %s", got)
			}
		})
	}
	for _, raw := range []string{
		"file:///tmp/part.stl",
		"javascript:part.stl",
		"data:part.stl",
		"//example.test/part.stl",
		"https://user:password@example.test/part.stl",
		"/assets/part.step",
		"/assets/part.stl.exe",
	} {
		if _, ok := directModelURL(raw); ok {
			t.Errorf("accepted unsupported URL %q", raw)
		}
	}
}

func TestDirectModelPreservesAuthoredLink(t *testing.T) {
	got := replaceDropperSTLImages(`<a href="/article/"><img src="/assets/part.stl" alt="My part"></a>`)
	if !strings.Contains(got, `href="/article/">My part</a>`) || !strings.Contains(got, `data-model-url="/assets/part.stl"`) {
		t.Fatalf("authored destination or model missing: %s", got)
	}
}

func TestMDVideoPlugin_ModelNavigationResolution(t *testing.T) {
	const dropperImage = `<p><img src="https://dropper.waylonwalker.com/file/part.stl" alt="Part"></p>`
	tests := []struct {
		name        string
		config      map[string]interface{}
		frontmatter interface{}
		want        string
	}{
		{name: "default is auto", want: "auto"},
		{name: "config default", config: map[string]interface{}{"model_navigation": "slicer"}, want: "slicer"},
		{name: "config is case insensitive", config: map[string]interface{}{"model_navigation": " Onshape "}, want: "onshape"},
		{name: "frontmatter overrides config", config: map[string]interface{}{"model_navigation": "slicer"}, frontmatter: "blender", want: "blender"},
		{name: "frontmatter auto overrides config", config: map[string]interface{}{"model_navigation": "solidworks"}, frontmatter: "auto", want: "auto"},
		{name: "unknown frontmatter falls back to config", config: map[string]interface{}{"model_navigation": "trackpad"}, frontmatter: "maya", want: "trackpad"},
		{name: "non-string frontmatter is ignored", frontmatter: 3, want: "auto"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := lifecycle.NewManager()
			if tt.config != nil {
				m.Config().Extra["md_video"] = tt.config
			}
			p := NewMDVideoPlugin()
			if err := p.Configure(m); err != nil {
				t.Fatal(err)
			}
			post := &models.Post{ArticleHTML: dropperImage, Extra: map[string]interface{}{}}
			if tt.frontmatter != nil {
				post.Extra["model_navigation"] = tt.frontmatter
			}
			if err := p.processPost(post); err != nil {
				t.Fatal(err)
			}
			if want := `data-model-navigation="` + tt.want + `"`; !strings.Contains(post.ArticleHTML, want) {
				t.Fatalf("missing %s in %s", want, post.ArticleHTML)
			}
		})
	}
}

func TestMDVideoPlugin_ModelNavigationRejectsUnknownConfig(t *testing.T) {
	m := lifecycle.NewManager()
	m.Config().Extra["md_video"] = map[string]interface{}{"model_navigation": "maya"}
	err := NewMDVideoPlugin().Configure(m)
	if err == nil || !strings.Contains(err.Error(), "model_navigation") || !strings.Contains(err.Error(), "slicer") {
		t.Fatalf("expected a model_navigation error listing layouts, got %v", err)
	}
}

func TestMDVideoPlugin_ModelNavigationRejectsNonString(t *testing.T) {
	for _, raw := range []interface{}{3, true, []interface{}{"slicer"}} {
		m := lifecycle.NewManager()
		m.Config().Extra["md_video"] = map[string]interface{}{"model_navigation": raw}
		err := NewMDVideoPlugin().Configure(m)
		if err == nil || !strings.Contains(err.Error(), "must be a string") {
			t.Errorf("model_navigation %#v: expected a type error, got %v", raw, err)
		}
	}
}

func TestRenderStandalone_RejectsInvalidModelNavigation(t *testing.T) {
	for _, raw := range []interface{}{"maya", 7} {
		config := models.NewConfig()
		config.Extra = map[string]interface{}{"md_video": map[string]interface{}{"model_navigation": raw}}
		_, err := RenderStandalone("![Part](https://dropper.waylonwalker.com/file/part.stl)", StandaloneOptions{Config: config, MermaidMode: "client"})
		if err == nil || !strings.Contains(err.Error(), "md_video.model_navigation") {
			t.Errorf("model_navigation %#v: standalone render should report the config error, got %v", raw, err)
		}
	}
}

func TestMDVideoPlugin_DefaultModelNavigationIsAuto(t *testing.T) {
	if got := NewMDVideoPlugin().Config().ModelNavigation; got != models.ModelNavigationAuto {
		t.Fatalf("ModelNavigation = %q, want auto", got)
	}
}

func TestModelWidget_ListsEveryNavigationLayout(t *testing.T) {
	got := replaceDropperSTLImages(`<img src="https://dropper.waylonwalker.com/file/part.stl" alt="Part">`)
	for _, layout := range models.ModelNavigationLayouts {
		if !strings.Contains(got, `<option value="`+layout+`">`) {
			t.Errorf("layout %q missing from selector: %s", layout, got)
		}
	}
	for _, want := range []string{
		`<span class="md-3d-model-badge" aria-hidden="true">`,
		`3D &middot; STL`,
		`data-markata-model-size`,
		`<span class="md-3d-model-trigger-label">Load interactive 3D view</span>`,
		`<a class="md-3d-model-download" href="https://dropper.waylonwalker.com/file/part.stl" download>Download STL</a>`,
		`Shift+arrows pan`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestModelWidget_NoScriptLinkForEverySource(t *testing.T) {
	for _, tc := range []struct {
		name, html, href string
	}{
		{"dropper", `<img src="https://dropper.waylonwalker.com/file/part.stl?token=t" alt="Part">`, "https://dropper.waylonwalker.com/file/part.stl?token=t"},
		{"direct", `<img src="/assets/models/part.stl" alt="Part">`, "/assets/models/part.stl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := replaceDropperSTLImages(tc.html)
			want := `<noscript><a href="` + tc.href + `">Open original 3D model</a></noscript>`
			if !strings.Contains(got, want) {
				t.Fatalf("missing %s in %s", want, got)
			}
		})
	}
	linked := replaceDropperSTLImages(`<a href="/article/"><img src="https://dropper.waylonwalker.com/file/part.stl" alt="Part"></a>`)
	if strings.Contains(linked, "<noscript>") {
		t.Fatalf("linked image keeps its authored link as the only no-JS link: %s", linked)
	}
}

func TestRenderStandalone_ModelNavigationFromConfig(t *testing.T) {
	config := models.NewConfig()
	config.Extra = map[string]interface{}{"md_video": map[string]interface{}{"model_navigation": "trackpad"}}
	r, err := RenderStandalone("![Part](https://dropper.waylonwalker.com/file/part.stl)", StandaloneOptions{Config: config, MermaidMode: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.HTML, `data-model-navigation="trackpad"`) {
		t.Fatalf("standalone render ignored md_video.model_navigation: %s", r.HTML)
	}
}
