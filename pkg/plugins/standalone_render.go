package plugins

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/alecthomas/chroma/v2/styles"

	"github.com/yuin/goldmark/text"
	xhtml "golang.org/x/net/html"

	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/palettes"
	"github.com/WaylonWalker/markata/pkg/themes"
	"github.com/WaylonWalker/markata/pkg/visualizations"
)

// StandaloneOptions configures rendering without a site build.
type StandaloneOptions struct {
	// Config applies site Markdown and highlighting settings when supplied.
	Config       *models.Config
	Unsafe       bool
	InlineAssets bool
	AssetBase    string
	// MermaidMode selects "go" (native SVG, default on native builds) or "client".
	MermaidMode string
	// KubernetesLabs selects "off" (default), "static", or experimental "interactive".
	KubernetesLabs string
	// ChartTable controls chart data fallbacks: "auto" (default; open, or the
	// site config's chartjs data_display, then collapsed once Chart.js draws),
	// "open" (stays open), or "closed" (hides data when scripts don't run).
	ChartTable string
	// OmitAssetContent keeps bundled assets linked and omits their bytes.
	// Browser hosts must export and serve the native presentation bundle.
	OmitAssetContent bool
	// SafeAttrs limits authored Markdown attributes to id, class, role,
	// title, aria-* and data-* (except data-markata-*), and link and image
	// URLs to a scheme allowlist. It cannot be combined with Unsafe.
	SafeAttrs bool
	// SafeDataAttrs extends the data-* names that authored attributes may
	// use without raw HTML (both default and SafeAttrs modes). Names must be
	// lowercase data-* outside data-markata-*.
	SafeDataAttrs []string
	// SafeIDPrefix, with SafeAttrs, is added to every authored and heading
	// ID, and to in-document links and ARIA references to them, so authored
	// IDs cannot clobber the host page's or Markata's generated IDs.
	SafeIDPrefix string
	// VideoHosts, when non-nil, lists the hosts whose video URLs may render
	// as <video>; other videos render as links. An empty, non-nil slice
	// allows none. Entries are "host", "host:port", ".example.com" for
	// subdomains, or VideoHostSelf for relative URLs. nil keeps the default.
	VideoHosts []string
	// IDPrefix namespaces every id the render generates and every reference
	// to one, so several documents can share a page. Empty adds no prefix.
	// See ValidateIDPrefix and spec/spec/RENDER_ID_PREFIX.md.
	IDPrefix string
}

const (
	standaloneFeatureTabs        = "tabs"
	standaloneFeatureAdmonitions = "admonitions"
	standaloneFeatureCode        = "code"
	standaloneFeatureRoads       = "roads"
	standaloneFeatureSTLModel    = "stl_model"
	standaloneFeature3MFModel    = "3mf_model"
	standaloneFeatureScrolly     = "scrolly"
)

// RenderAsset is an ordered dependency for a rendered Markdown fragment.
type RenderAsset struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Placement string `json:"placement"`
	Content   string `json:"content,omitempty"`
	URL       string `json:"url,omitempty"`
	Module    bool   `json:"module,omitempty"`
}

// StandaloneResult includes markup and everything needed to present it.
type StandaloneResult struct {
	SchemaVersion    int             `json:"schema_version"`
	HTML             string          `json:"html"`
	Features         map[string]bool `json:"features"`
	Assets           []RenderAsset   `json:"assets"`
	ExternalURLs     []string        `json:"external_urls"`
	HeadHTML         string          `json:"head_html"`
	BodyEndHTML      string          `json:"body_end_html"`
	omitAssetContent bool
	inlineAssets     bool
	ids              elementIDs
}

// RenderStandalone uses the site's Markdown, Mermaid, and Chart.js renderers.
// It performs no network access or filesystem writes. Hosts may supply site config.
func RenderStandalone(source string, options StandaloneOptions) (*StandaloneResult, error) {
	return NewStandaloneRenderer(options).Render(source)
}

// StandaloneRenderer reuses a configured Markdown parser for sequential renders.
// It is not safe for concurrent use.
type StandaloneRenderer struct {
	parser  *RenderMarkdownPlugin
	options StandaloneOptions
	// videoHosts is the parsed VideoHosts policy; optionsErr reports
	// invalid options from every Render call.
	videoHosts *videoHostPolicy
	optionsErr error
}

// SourceLines returns the zero-based source line for each top-level rendered block.
// It uses the same parser as Render so custom Markdown blocks keep their position.
func (renderer *StandaloneRenderer) SourceLines(source string) []int {
	prepared := []byte(prepareMarkdownAttribution(source))
	root := renderer.parser.md.Parser().Parse(text.NewReader(prepared))
	lines := make([]int, 0)
	for node := root.FirstChild(); node != nil; node = node.NextSibling() {
		start := node
		for start.Lines().Len() == 0 && start.FirstChild() != nil {
			start = start.FirstChild()
		}
		if start.Lines().Len() == 0 {
			continue
		}
		offset := start.Lines().At(0).Start
		line := 0
		for _, b := range prepared[:offset] {
			if b == '\n' {
				line++
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// NewStandaloneRenderer creates a renderer for a persistent host or worker.
func NewStandaloneRenderer(options StandaloneOptions) *StandaloneRenderer {
	renderer := &StandaloneRenderer{options: options}
	policy, err := newAuthorAttributePolicy(options.SafeAttrs, options.SafeDataAttrs, options.SafeIDPrefix)
	switch {
	case err != nil:
		renderer.optionsErr, policy = err, nil
	case options.Unsafe && options.SafeAttrs:
		renderer.optionsErr = errSafeAttrsWithUnsafe
	case options.Unsafe:
		policy = nil // raw HTML writes attributes as authored
	}
	p := &RenderMarkdownPlugin{md: newMarkdownRenderer(palettes.DefaultChromaThemeDark, false, DefaultMarkdownExtensionConfig(), options.Unsafe, policy)}
	if options.Config != nil {
		extra := map[string]interface{}{"theme": options.Config.Theme, "models_config": options.Config, "markdown": options.Config.MarkdownConfig}
		chroma, numbers := p.resolveHighlightConfig(extra)
		p.md = newMarkdownRenderer(chroma, numbers, p.resolveExtensionConfig(extra), options.Unsafe, policy)
	}
	renderer.parser = p
	hosts, err := newVideoHostPolicy(options.VideoHosts)
	if err != nil && renderer.optionsErr == nil {
		renderer.optionsErr = err
	}
	renderer.videoHosts = hosts
	return renderer
}

// errSafeAttrsWithUnsafe rejects a contradictory option pair: raw HTML can
// write any attribute, so safe attribute mode could not hold.
var errSafeAttrsWithUnsafe = errors.New("safe_attrs cannot be combined with unsafe raw HTML")

// Render renders one independent document with fresh IDs and feature signals.
func (renderer *StandaloneRenderer) Render(source string) (*StandaloneResult, error) {
	return renderer.RenderWithIDPrefix(source, renderer.options.IDPrefix)
}

// RenderWithIDPrefix renders one document whose generated ids all start with
// prefix, overriding the renderer's IDPrefix option. Persistent hosts use it
// to vary the prefix per document without configuring another parser.
func (renderer *StandaloneRenderer) RenderWithIDPrefix(source, prefix string) (*StandaloneResult, error) {
	p, options := renderer.parser, renderer.options
	if renderer.optionsErr != nil {
		return nil, renderer.optionsErr
	}
	options.IDPrefix = prefix
	if err := validateStandaloneRenderOptions(options); err != nil {
		return nil, err
	}
	chartTable, err := standaloneChartDataDisplay(options)
	if err != nil {
		return nil, err
	}
	source = prepareStandaloneSource(source, options.Config)
	post := &models.Post{Content: source, Extra: map[string]interface{}{}}
	article, err := p.renderArticleHTML(source, idPrefixParseOption(prefix)...)
	if err != nil {
		return nil, fmt.Errorf("render markdown: %w", err)
	}
	post.ArticleHTML = article
	if mdVideoEnabled(options.Config) {
		navigation, err := mdVideoModelNavigation(options.Config)
		if err != nil {
			return nil, err
		}
		modelOptions := modelWidgetOptions{navigation: navigation}
		if options.Config != nil {
			modelOptions.trustedDomains = options.Config.Templates.Media.TrustedDomains
			modelOptions.customTrust = true
		}
		post.ArticleHTML = replaceModelImages(post.ArticleHTML, modelOptions)
	}
	r := &StandaloneResult{omitAssetContent: options.OmitAssetContent, inlineAssets: options.InlineAssets, SchemaVersion: StandaloneSchemaVersion, Features: map[string]bool{featureFenceMermaid: false, featureFenceChartJS: false, excalidrawName: false, standaloneFeatureSTLModel: false, standaloneFeature3MFModel: false}, Assets: []RenderAsset{}, ExternalURLs: []string{}}
	r.ids = elementIDs{prefix: prefix}
	r.applyStandaloneTransforms(post, options.Config)
	if err := r.renderDiagrams(post, options, chartTable); err != nil {
		return nil, err
	}
	// After every transform that can emit <video>, before feature detection.
	post.ArticleHTML = applyVideoHostPolicy(post.ArticleHTML, renderer.videoHosts, options.Config)
	r.Features["kubernetes_labs"], r.Features["kubernetes_labs_error"] = false, false
	labHTML := ""
	if options.KubernetesLabs == labModeStatic || options.KubernetesLabs == labModeInteractive {
		labHTML = r.renderStandaloneLabs(expandStandaloneIcons(post.ArticleHTML), options.KubernetesLabs)
		// Lab fallback tables and YAML are read-only, not enhancement targets.
		post.ArticleHTML = standaloneLabBlockPattern.ReplaceAllString(post.ArticleHTML, "")
	}
	post.Extra = map[string]interface{}{}
	p.detectCSSRequirements(post)
	r.HTML = expandStandaloneIcons(post.ArticleHTML)
	r.Features[standaloneFeatureSTLModel], r.Features[standaloneFeature3MFModel] = standaloneModelFeatures(r.HTML)
	r.detectEnhancements()
	for signal, feature := range map[string]string{
		"needs_code_css": standaloneFeatureCode, "needs_admonitions_css": standaloneFeatureAdmonitions,
		"needs_roads": standaloneFeatureRoads, "has_figure": "figures", "has_anchor_links": "anchors",
		"needs_md_tabs": standaloneFeatureTabs, "needs_md_scrolly": standaloneFeatureScrolly,
	} {
		r.Features[feature] = post.Extra[signal] == true
	}
	if err := r.addPresentationAssets(); err != nil {
		return nil, err
	}
	if labHTML != "" {
		r.HTML = labHTML
	}
	if err := r.addLabFeatureAssets(options); err != nil {
		return nil, err
	}
	r.writeTags(options)
	return r, nil
}

// addLabFeatureAssets adds the interactive lab runtime when the lab feature is on.
func (r *StandaloneResult) addLabFeatureAssets(options StandaloneOptions) error {
	if r.Features["kubernetes_labs"] && options.KubernetesLabs == labModeInteractive {
		return r.addLabAssets(options)
	}
	return nil
}

// writeTags renders the ordered asset manifest into head and body-end tags.
func (r *StandaloneResult) writeTags(options StandaloneOptions) {
	for _, asset := range r.Assets {
		tag := asset.tag(options)
		if asset.Placement == "head" {
			r.HeadHTML += tag + "\n"
		} else {
			r.BodyEndHTML += tag + "\n"
		}
	}
}

// validateStandaloneRenderOptions rejects per-render options before any work.
func validateStandaloneRenderOptions(options StandaloneOptions) error {
	if err := ValidateIDPrefix(options.IDPrefix); err != nil {
		return err
	}
	return validateStandaloneKubernetesLabs(options.KubernetesLabs)
}

func validateStandaloneKubernetesLabs(mode string) error {
	if mode != "" && mode != labModeOff && mode != labModeStatic && mode != labModeInteractive {
		return fmt.Errorf("unsupported standalone Kubernetes labs mode %q", mode)
	}
	return nil
}

// standaloneMermaidMode resolves the explicit, configured, or build-default Mermaid mode.
func standaloneMermaidMode(options StandaloneOptions) (string, error) {
	mode := options.MermaidMode
	if mode == "" && options.Config != nil && options.Config.Extra != nil {
		switch raw := options.Config.Extra["mermaid"].(type) {
		case map[string]interface{}:
			if configured, ok := raw["mode"].(string); ok {
				mode = configured
			}
		case models.MermaidConfig:
			mode = raw.Mode
		}
	}
	if mode == "" {
		// WASM builds only advertise client rendering; do not select a Go
		// renderer that is unavailable in the browser worker.
		mode = mermaidModeClient
		for _, supported := range availableMermaidModes() {
			if supported == mermaidModeGo {
				mode = mermaidModeGo
				break
			}
		}
	}
	if mode != mermaidModeClient && mode != mermaidModeGo {
		return "", fmt.Errorf("unsupported standalone Mermaid mode %q", mode)
	}
	return mode, nil
}

func (r *StandaloneResult) renderDiagrams(post *models.Post, options StandaloneOptions, chartTable standaloneChartTable) error {
	if err := r.renderExcalidraw(post, options); err != nil {
		return fmt.Errorf("render excalidraw: %w", err)
	}
	mermaid := NewMermaidPlugin()
	mermaid.config.Lightbox = false
	mermaid.escapeClientSource = true
	mermaid.ids = r.ids
	mode, err := standaloneMermaidMode(options)
	if err != nil {
		return err
	}
	mermaid.config.Mode = mode
	if mode == mermaidModeGo {
		if options.Config != nil {
			mermaid.paletteColors = resolvePaletteColors(map[string]interface{}{"theme": options.Config.Theme})
			if raw, ok := options.Config.Extra["mermaid"].(map[string]interface{}); ok {
				mermaid.parseGoConfig(raw)
			}
		}
		renderer, err := newMermaidRenderer(mermaid.config, mermaid.paletteColors)
		if err != nil {
			return fmt.Errorf("initialize native mermaid: %w", err)
		}
		mermaid.renderer = renderer
		defer renderer.close()
	}
	var mermaidScript string
	mermaid.scriptCollector = func(fragment string) {
		mermaidScript = strings.Replace(fragment, mermaid.mermaidImportJS(), "const mermaid = window.mermaid;\n", 1)
	}
	hasMermaid := strings.Contains(post.ArticleHTML, `class="language-mermaid"`) || strings.Contains(post.ArticleHTML, `class="mermaid"`)
	if err := mermaid.processPost(post); err != nil {
		return fmt.Errorf("render mermaid: %w", err)
	}
	if mode == mermaidModeGo && hasMermaid {
		r.Features["mermaid"] = true
	}
	if mermaidScript != "" {
		r.Features["mermaid"] = true
		if err := r.addDiagramLibrary(featureFenceMermaid, mode); err != nil {
			return err
		}
		r.collectScripts(mermaidScript)
	}
	chart := NewChartJSPlugin()
	chart.ids = r.ids
	chart.config.DataDisplay, chart.afterInit = chartTable.display, chartTable.afterInit
	var libraryErr error
	chart.scriptCollector = func(fragment string) {
		// The bundled library replaces the plugin's external script tag. It
		// takes that tag's manifest position, so initializer IDs are unchanged.
		r.Features[featureFenceChartJS] = true
		if err := r.addDiagramLibrary(featureFenceChartJS, mode); err != nil {
			libraryErr = err
			return
		}
		r.collectScripts(chartScriptSrcPattern.ReplaceAllString(fragment, ""))
	}
	if err := chart.processPost(post); err != nil {
		return fmt.Errorf("render chartjs: %w", err)
	}
	if libraryErr != nil {
		return fmt.Errorf("read chart library: %w", libraryErr)
	}
	return nil
}

// chartScriptSrcPattern matches the external Chart.js tag that the chartjs
// plugin emits ahead of its initializer.
var chartScriptSrcPattern = regexp.MustCompile(`<script src="[^"]*"></script>`)

func (r *StandaloneResult) renderExcalidraw(post *models.Post, options StandaloneOptions) error {
	if !parseExcalidrawConfig(configExtra(options.Config)).Enabled || !excalidrawCodeBlockPattern.MatchString(post.ArticleHTML) {
		return nil
	}
	if len(availableExcalidrawModes()) == 0 {
		return fmt.Errorf("static Excalidraw rendering is unavailable in this build")
	}
	config := parseExcalidrawConfig(configExtra(options.Config))
	renderer, err := newExcalidrawRenderer(config, excalidrawDarkMode(options.Config))
	if err != nil {
		return err
	}
	defer renderer.Close()
	var pipeline visualizations.Pipeline
	updated, _, err := replaceExcalidrawBlocksForMode(post.ArticleHTML, excalidrawModeAllowsImages(config.Mode), func(sceneSource string) (visualizations.Asset, error) {
		return pipeline.Compile(context.Background(), renderer, visualizations.Request{Source: sceneSource})
	}, inlineExcalidrawFigure)
	if err != nil {
		return err
	}
	post.ArticleHTML = updated
	r.Features["excalidraw"] = true
	return nil
}

func configExtra(config *models.Config) map[string]any {
	if config == nil {
		return nil
	}
	return config.Extra
}

func inlineExcalidrawFigure(asset visualizations.Asset, alt string) (string, error) {
	if _, err := visualizations.NewSVGAssetWithPolicy(asset.SVG, asset.Policy); err != nil {
		return "", err
	}
	return `<figure class="markata-visualization"><img src="data:image/svg+xml;base64,` + base64.StdEncoding.EncodeToString(asset.SVG) +
		`" width="` + fmt.Sprint(asset.Width) + `" height="` + fmt.Sprint(asset.Height) +
		`" loading="lazy" decoding="async" alt="` + html.EscapeString(alt) + `"></figure>`, nil
}

func (r *StandaloneResult) addPresentationAssets() error {
	// Put styles before scripts while preserving generated dependency order.
	scripts := r.Assets
	r.Assets = []RenderAsset{}
	files := []string{"css/variables.css", "css/main.css", "css/components.css"}
	for _, item := range []struct{ feature, path string }{
		{standaloneFeatureAdmonitions, "css/admonitions.css"}, {standaloneFeatureCode, "css/code.css"},
		{featureFenceMermaid, "css/mermaid.css"}, {standaloneFeatureRoads, "css/roads.css"},
		{standaloneFeatureScrolly, "css/md-scrolly.css"},
	} {
		if r.Features[item.feature] {
			files = append(files, item.path)
		}
	}
	for _, name := range files {
		if err := r.addBundled(name, "style", "head"); err != nil {
			return err
		}
	}
	if r.Features["code"] {
		css, err := NewChromaCSSPlugin().generateThemeCSS(styles.Get(palettes.DefaultChromaThemeDark))
		if err != nil {
			return fmt.Errorf("generate highlighting CSS: %w", err)
		}
		r.Assets = append(r.Assets, RenderAsset{ID: "css/chroma.css", Kind: "style", Placement: "head", Content: css})
		if err := r.addBundled("js/code-chrome.js", standaloneScriptKind, "body_end"); err != nil {
			return err
		}
	}
	for _, item := range []struct{ feature, path string }{
		{standaloneFeatureRoads, "js/roads.js"}, {"tables", "js/sortable-tables.js"},
		{"checklists", "js/markdown-checklists.js"},
		{standaloneFeatureTabs, "js/md-tabs.js"}, {standaloneFeatureScrolly, "js/md-scrolly.js"},
	} {
		if r.Features[item.feature] {
			if err := r.addBundled(item.path, standaloneScriptKind, "body_end"); err != nil {
				return err
			}
		}
	}
	if modelAssets := standaloneModelFeatureAssets(r.Features[standaloneFeatureSTLModel], r.Features[standaloneFeature3MFModel]); len(modelAssets) > 0 {
		kind := "resource"
		if r.inlineAssets {
			kind = standaloneScriptKind
		}
		for _, name := range modelAssets {
			if err := r.addBundled(name, kind, "body_end"); err != nil {
				return err
			}
		}
		if err := r.addBundled("js/md-3d-model.js", standaloneScriptKind, "body_end"); err != nil {
			return err
		}
	}
	r.Assets = append(r.Assets, scripts...)
	return nil
}

// standaloneModelFeatures reports which model adapters articleHTML uses.
// Preserve the legacy STL feature and markup for older standalone consumers:
// stl_model is true for the legacy data-markata-stl-model marker as well as
// the generic widget with the STL format.
func standaloneModelFeatures(articleHTML string) (stl, threeMF bool) {
	generic := strings.Contains(articleHTML, `data-markata-model`)
	stl = strings.Contains(articleHTML, `data-markata-stl-model`) ||
		(generic && strings.Contains(articleHTML, `data-model-format="stl"`))
	threeMF = generic && strings.Contains(articleHTML, `data-model-format="3mf"`)
	return stl, threeMF
}

// standaloneModelAssets selects bundled resources for the model adapters
// that articleHTML uses.
func standaloneModelAssets(articleHTML string) []string {
	return standaloneModelFeatureAssets(standaloneModelFeatures(articleHTML))
}

// standaloneModelFeatureAssets lists the shared Three.js runtime and the
// loaders for enabled adapters only, so asset queries can select them by
// feature name without HTML. Adapter paths are constants, never derived from
// authored format attributes.
func standaloneModelFeatureAssets(stl, threeMF bool) []string {
	const vendor = "assets/vendor/three-r128/"
	if !stl && !threeMF {
		return nil
	}
	assets := []string{vendor + "three.min.js", vendor + "OrbitControls.js", vendor + "BufferGeometryUtils.js"}
	if stl {
		assets = append(assets, vendor+"STLLoader.js")
	}
	if threeMF {
		// The bounded package reader must load before the 3MF loader.
		assets = append(assets, vendor+"markata-3mf-package.js", vendor+"3MFLoader.js")
	}
	return assets
}

func (r *StandaloneResult) addBundled(name, kind, placement string) error {
	var content []byte
	var err error
	if !r.omitAssetContent {
		content, err = themes.ReadStatic(name)
	}
	if err != nil {
		return fmt.Errorf("read render asset %s: %w", name, err)
	}
	r.Assets = append(r.Assets, RenderAsset{ID: name, Kind: kind, Placement: placement, Content: string(content)})
	return nil
}

func (r *StandaloneResult) detectEnhancements() {
	r.Features["tables"], r.Features["checklists"] = false, false
	z := xhtml.NewTokenizer(strings.NewReader(r.HTML))
	for {
		t := z.Next()
		if t == xhtml.ErrorToken {
			return
		}
		if t != xhtml.StartTagToken {
			continue
		}
		token := z.Token()
		if token.Data == "table" {
			r.Features["tables"] = true
		}
		for _, attr := range token.Attr {
			if attr.Key == htmlAttrClass {
				for _, class := range strings.Fields(attr.Val) {
					if class == "md-checklist" {
						r.Features["checklists"] = true
					}
				}
			}
		}
	}
}

// collectScripts parses only script tags generated by the rendering plugins.
// Authored HTML is never moved into the dependency manifest.
func (r *StandaloneResult) collectScripts(fragment string) {
	z := xhtml.NewTokenizer(strings.NewReader(fragment))
	for {
		t := z.Next()
		if t == xhtml.ErrorToken {
			return
		}
		if t != xhtml.StartTagToken {
			continue
		}
		token := z.Token()
		if token.Data != standaloneScriptKind {
			continue
		}
		a := RenderAsset{ID: fmt.Sprintf("generated-%d", len(r.Assets)), Kind: standaloneScriptKind, Placement: "body_end"}
		for _, attr := range token.Attr {
			if attr.Key == "src" {
				a.URL = attr.Val
			}
			if attr.Key == "type" && attr.Val == "module" {
				a.Module = true
			}
		}
		for {
			t = z.Next()
			if t == xhtml.ErrorToken || t == xhtml.EndTagToken {
				break
			}
			if t == xhtml.TextToken {
				a.Content += string(z.Text())
			}
		}
		r.Assets = append(r.Assets, a)
	}
}

func (a RenderAsset) tag(options StandaloneOptions) string {
	if a.Kind == "resource" {
		return ""
	}
	url := a.URL
	lab := strings.HasPrefix(a.ID, standaloneLabAssetPrefix)
	bundled := strings.HasPrefix(a.ID, "css/") || strings.HasPrefix(a.ID, "js/") || strings.HasPrefix(a.ID, "assets/vendor/") || lab
	if bundled && (!options.InlineAssets || options.OmitAssetContent) {
		base := options.AssetBase
		if base == "" {
			base = "/markata-assets"
		}
		url = strings.TrimRight(base, "/") + "/" + a.ID
	}
	if a.Kind == "style" {
		if url != "" {
			return `<link rel="stylesheet" href="` + html.EscapeString(url) + `">`
		}
		if lab {
			return "<style>" + a.Content + "</style>"
		}
		return "<style>" + strings.ReplaceAll(a.Content, "</style", `<\/style`) + "</style>"
	}
	typeAttr := ""
	if a.Module {
		typeAttr = ` type="module"`
	}
	if url != "" {
		return `<script` + typeAttr + ` src="` + html.EscapeString(url) + `"></script>`
	}
	if lab {
		return "<script" + typeAttr + ">" + a.Content + "</script>"
	}
	return "<script" + typeAttr + ">" + strings.ReplaceAll(a.Content, "</script", `<\/script`) + "</script>"
}
