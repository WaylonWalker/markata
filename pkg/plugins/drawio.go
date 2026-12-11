package plugins

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/visualizations"
)

const drawioName = "drawio"

var drawioCodeBlockPattern = regexp.MustCompile(`(?s)<pre><code class="language-drawio"[^>]*>(.*?)</code></pre>`)

type drawioPlugin struct {
	enabled bool
	assets  []visualizations.Asset
}

func (*drawioPlugin) Name() string { return drawioName }

func (*drawioPlugin) Priority(stage lifecycle.Stage) int {
	switch stage {
	case lifecycle.StageRender:
		return lifecycle.PriorityLate
	case lifecycle.StageWrite:
		return lifecycle.PriorityEarly
	default:
		return lifecycle.PriorityDefault
	}
}

func drawioEnabled(extra map[string]any) bool {
	if raw, ok := extra[drawioName].(map[string]any); ok {
		if enabled, ok := raw["enabled"].(bool); ok {
			return enabled
		}
	}
	return true
}

func (p *drawioPlugin) Configure(m *lifecycle.Manager) error {
	p.enabled = drawioAvailable && drawioEnabled(m.Config().Extra)
	return nil
}

func (p *drawioPlugin) Render(m *lifecycle.Manager) (err error) {
	p.assets = nil
	if !p.enabled {
		return nil
	}
	posts := m.FilterPosts(func(post *models.Post) bool {
		return !post.Skip && !post.Draft && !post.Private && drawioCodeBlockPattern.MatchString(post.ArticleHTML)
	})
	if len(posts) == 0 {
		return nil
	}

	siteConfig, hasSiteConfig := m.Config().Extra["models_config"].(*models.Config)
	if !hasSiteConfig {
		siteConfig = nil
	}
	renderer := newDrawioEngine()
	var pipeline visualizations.Pipeline
	siteURL := ""
	if siteConfig != nil {
		siteURL = siteConfig.URL
	}
	basePath, err := excalidrawAssetBasePath(siteURL)
	if err != nil {
		return fmt.Errorf("resolve Draw.io asset base path: %w", err)
	}
	var assetsMu sync.Mutex
	assetsByPath := make(map[string]visualizations.Asset)
	if err := m.ProcessPostsSliceConcurrently(posts, func(post *models.Post) error {
		updated, assets, renderErr := replaceDrawioBlocks(post.ArticleHTML, func(sceneSource string) (visualizations.Asset, error) {
			return pipeline.Compile(context.Background(), renderer, visualizations.Request{Source: sceneSource})
		}, func(asset visualizations.Asset, alt string) (string, error) {
			return visualizations.FigureHTMLWithBasePath(asset, alt, "", false, basePath)
		})
		if renderErr != nil {
			return fmt.Errorf("post %s: %w", post.Path, renderErr)
		}
		post.ArticleHTML = updated
		assetsMu.Lock()
		for _, asset := range assets {
			assetsByPath[asset.Path] = asset
		}
		assetsMu.Unlock()
		return nil
	}); err != nil {
		return fmt.Errorf("render Draw.io scenes: %w", err)
	}

	paths := make([]string, 0, len(assetsByPath))
	for assetPath := range assetsByPath {
		paths = append(paths, assetPath)
	}
	sort.Strings(paths)
	for _, assetPath := range paths {
		p.assets = append(p.assets, assetsByPath[assetPath])
	}
	return nil
}

func (p *drawioPlugin) Write(m *lifecycle.Manager) error {
	for _, asset := range p.assets {
		if _, err := visualizations.Publish(m.Config().OutputDir, asset); err != nil {
			return fmt.Errorf("publish Draw.io SVG: %w", err)
		}
	}
	return nil
}

func drawioAlt(source string) (string, error) {
	// Prefer accessible diagram labels when the XML contains them directly.
	decoder := xml.NewDecoder(strings.NewReader(source))
	var labels []string
	for len(labels) < 8 {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read diagram labels: %w", err)
		}
		if element, ok := token.(xml.StartElement); ok && element.Name.Local == "mxCell" {
			for _, attr := range element.Attr {
				if attr.Name.Local == "value" && attr.Value != "" {
					labels = append(labels, strings.Join(strings.Fields(attr.Value), " "))
				}
			}
		}
	}
	if len(labels) == 0 {
		return "Draw.io diagram", nil
	}
	alt := []rune(strings.Join(labels, "; "))
	if len(alt) > 180 {
		alt = append(alt[:177], '…')
	}
	return string(alt), nil
}

func replaceDrawioBlocks(
	article string,
	render func(string) (visualizations.Asset, error),
	figure func(visualizations.Asset, string) (string, error),
) (string, []visualizations.Asset, error) {
	return replaceStaticDiagramBlocks(article, drawioCodeBlockPattern, drawioAlt, drawioName, render, figure)
}

func (r *StandaloneResult) renderDrawio(post *models.Post, options StandaloneOptions) error {
	if !drawioAvailable || !drawioEnabled(configExtra(options.Config)) || !drawioCodeBlockPattern.MatchString(post.ArticleHTML) {
		return nil
	}
	var pipeline visualizations.Pipeline
	engine := newDrawioEngine()
	updated, _, err := replaceDrawioBlocks(post.ArticleHTML, func(source string) (visualizations.Asset, error) {
		return pipeline.Compile(context.Background(), engine, visualizations.Request{Source: source})
	}, inlineExcalidrawFigure)
	if err != nil {
		return err
	}
	post.ArticleHTML = updated
	r.Features[drawioName] = true
	return nil
}
