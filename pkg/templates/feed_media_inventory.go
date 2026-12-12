package templates

import (
	"strings"

	"golang.org/x/net/html"

	"github.com/WaylonWalker/markata/pkg/models"
)

const (
	inventoryImages     = "images"
	inventoryVideos     = "videos"
	inventoryModels     = "models"
	inventoryGalleries  = "galleries"
	inventoryAudio      = "audio"
	inventoryEmbeds     = "embeds"
	inventoryImageField = "image"
	inventoryVideoField = "video"
	inventoryModelField = "model"
	inventorySource     = "src"
	inventoryImageTag   = "img"
	inventoryYouTubeTag = "lite-youtube"
	inventoryHref       = "href"
	inventoryEmbedAttr  = "data-markata-embed"
	inventoryEmbedValue = "external"
)

type feedInventoryRow struct {
	Kind  string
	Label string
	Count int
}

type feedInventory struct {
	Total int
	Rows  []feedInventoryRow
}

type inventoryCollector struct {
	counts map[string]int
	seen   map[string]bool
}

func (c inventoryCollector) add(kind, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return
	}
	key := kind + ":" + OriginalMediaURL(raw)
	if c.seen[key] {
		return
	}
	c.seen[key] = true
	c.counts[kind]++
}

func inventoryKind(raw string) string {
	switch extensionFromURL(raw) {
	case ".stl", ".3mf", ".obj", ".glb", ".gltf", ".ply", ".step", ".stp":
		return inventoryModels
	case ".mp4", ".webm", ".mov", ".m4v", ".ogv":
		return inventoryVideos
	case ".mp3", ".wav", ".flac", ".m4a", ".ogg":
		return inventoryAudio
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".svg":
		return inventoryImages
	}
	return ""
}

func tokenAttrs(token html.Token) map[string]string {
	attrs := make(map[string]string, len(token.Attr))
	for _, attr := range token.Attr {
		attrs[attr.Key] = attr.Val
	}
	return attrs
}

func (c inventoryCollector) collectToken(tag string, attrs map[string]string, inEmbedCard bool) {
	src := attrs[inventorySource]
	switch tag {
	case inventoryImageTag:
		// A link-preview image belongs to the linked page, not this post.
		if !inEmbedCard {
			c.add(inventoryImages, src)
		}
	case inventoryVideoField:
		c.add(inventoryVideos, src)
	case inventoryAudio:
		c.add(inventoryAudio, src)
	case "model-viewer":
		c.add(inventoryModels, src)
	case "a":
		if inventoryKind(attrs[inventoryHref]) == inventoryModels {
			c.add(inventoryModels, attrs[inventoryHref])
		}
	case "source":
		kind := inventoryKind(src)
		if kind == inventoryVideos || kind == inventoryAudio || kind == inventoryModels {
			c.add(kind, src)
		}
	case inventoryYouTubeTag:
		c.add(inventoryVideos, attrs["videoid"])
	case "iframe":
		c.add(inventoryEmbeds, src)
	}
}

func (c inventoryCollector) total() int {
	total := 0
	for _, count := range c.counts {
		total += count
	}
	return total
}

// isEmbedCard matches the external embed card wrapper, the same marker the
// image index uses to exclude link-preview images.
func isEmbedCard(attrs map[string]string) bool {
	value := strings.ToLower(strings.TrimSpace(attrs[inventoryEmbedAttr]))
	return value == "true" || value == inventoryEmbedValue
}

// embedCard tracks one open external embed card while tokenizing.
type embedCard struct {
	depth  int
	before int
	href   string
}

func (c inventoryCollector) collectArticle(article string) {
	z := html.NewTokenizer(strings.NewReader(article))
	var card *embedCard
	for {
		typ := z.Next()
		switch typ {
		case html.ErrorToken:
			return
		case html.StartTagToken, html.SelfClosingTagToken:
			token := z.Token()
			attrs := tokenAttrs(token)
			if card == nil {
				if typ == html.StartTagToken && isEmbedCard(attrs) {
					card = &embedCard{depth: 1, before: c.total()}
					continue
				}
				c.collectToken(token.Data, attrs, false)
				continue
			}
			if typ == html.StartTagToken && !htmlVoidElements[token.Data] {
				card.depth++
			}
			if token.Data == "a" && card.href == "" {
				card.href = attrs[inventoryHref]
			}
			c.collectToken(token.Data, attrs, true)
		case html.EndTagToken:
			if card == nil {
				continue
			}
			card.depth--
			if card.depth == 0 {
				// A card without its own iframe or video is one link embed.
				if c.total() == card.before {
					c.add(inventoryEmbeds, card.href)
				}
				card = nil
			}
		case html.TextToken, html.CommentToken, html.DoctypeToken:
		}
	}
}

var htmlVoidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, inventoryImageTag: true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

func (c inventoryCollector) collectFrontmatter(extra map[string]interface{}) {
	for _, field := range []string{inventoryImageField, "cover", "cover_image", inventoryVideoField, inventoryAudio, inventoryModelField} {
		raw, ok := extra[field].(string)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		kind := inventoryKind(raw)
		if kind == "" {
			switch field {
			case inventoryVideoField:
				kind = inventoryVideos
			case inventoryAudio:
				kind = inventoryAudio
			case inventoryModelField:
				kind = inventoryModels
			default:
				kind = inventoryImages
			}
		}
		c.add(kind, raw)
	}
}

func (c inventoryCollector) collectGallery(raw interface{}) {
	var photos []map[string]interface{}
	switch values := raw.(type) {
	case []map[string]interface{}:
		photos = values
	case []interface{}:
		for _, value := range values {
			if photo, ok := value.(map[string]interface{}); ok {
				photos = append(photos, photo)
			}
		}
	}
	hasGallery := false
	for _, photo := range photos {
		src, ok := photo[inventorySource].(string)
		if ok && strings.TrimSpace(src) != "" {
			c.add(inventoryImages, src)
			hasGallery = true
		}
	}
	if hasGallery {
		c.counts[inventoryGalleries]++
	}
}

// feedMediaInventory counts distinct source URLs by kind. Galleries are
// additional collections: their member assets are counted once as images.
func feedMediaInventory(p *models.Post) feedInventory {
	c := inventoryCollector{counts: make(map[string]int), seen: make(map[string]bool)}
	c.collectArticle(p.ArticleHTML)
	c.collectFrontmatter(p.Extra)
	c.collectGallery(p.Extra["gallery"])
	result := feedInventory{}
	for _, row := range []feedInventoryRow{
		{Kind: inventoryImages, Label: "Images"},
		{Kind: inventoryVideos, Label: "Videos"},
		{Kind: inventoryModels, Label: "3D models"},
		{Kind: inventoryGalleries, Label: "Galleries"},
		{Kind: inventoryAudio, Label: "Audio"},
		{Kind: inventoryEmbeds, Label: "Embeds"},
	} {
		row.Count = c.counts[row.Kind]
		if row.Count > 0 {
			result.Total += row.Count
			result.Rows = append(result.Rows, row)
		}
	}
	return result
}
