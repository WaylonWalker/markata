package templates

import (
	"strings"

	"github.com/WaylonWalker/markata/pkg/models"
	"golang.org/x/net/html"
)

// feedMediaInventory counts distinct source URLs by kind, not thumbnails or
// responsive variants. It uses rendered article markup rather than prose.
func feedMediaInventory(p *models.Post) map[string]int {
	counts := make(map[string]int)
	seen := make(map[string]bool)
	add := func(kind, raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" || strings.HasPrefix(raw, "#") {
			return
		}
		key := kind + ":" + OriginalMediaURL(raw)
		if seen[key] {
			return
		}
		seen[key] = true
		counts[kind]++
	}
	classify := func(raw string) string {
		switch extensionFromURL(raw) {
		case ".stl", ".3mf", ".obj", ".glb", ".gltf", ".ply", ".step", ".stp":
			return "models"
		case ".mp4", ".webm", ".mov", ".m4v", ".ogv":
			return "videos"
		case ".mp3", ".wav", ".flac", ".m4a", ".ogg":
			return "audio"
		case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".svg":
			return "images"
		}
		return ""
	}
	z := html.NewTokenizer(strings.NewReader(p.ArticleHTML))
	for {
		typ := z.Next()
		if typ == html.ErrorToken {
			break
		}
		if typ != html.StartTagToken && typ != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		attrs := make(map[string]string, len(token.Attr))
		for _, attr := range token.Attr {
			attrs[attr.Key] = attr.Val
		}
		switch token.Data {
		case "img":
			add("images", attrs["src"])
		case "video":
			add("videos", attrs["src"])
		case "audio":
			add("audio", attrs["src"])
		case "model-viewer":
			add("models", attrs["src"])
		case "a":
			if classify(attrs["href"]) == "models" {
				add("models", attrs["href"])
			}
		case "source":
			kind := classify(attrs["src"])
			if kind == "videos" || kind == "audio" || kind == "models" {
				add(kind, attrs["src"])
			}
		case "lite-youtube":
			add("videos", attrs["videoid"])
		case "iframe":
			add("embeds", attrs["src"])
		}
	}
	for _, field := range []string{"image", "cover", "cover_image", "video", "audio", "model"} {
		raw, ok := p.Extra[field].(string)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		kind := classify(raw)
		if kind == "" {
			switch field {
			case "video":
				kind = "videos"
			case "audio":
				kind = "audio"
			case "model":
				kind = "models"
			default:
				kind = "images"
			}
		}
		add(kind, raw)
	}
	return counts
}
