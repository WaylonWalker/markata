package workbench

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"

	"github.com/WaylonWalker/markata/pkg/filter"
	"github.com/WaylonWalker/markata/pkg/lsp"
	"github.com/WaylonWalker/markata/pkg/models"
)

type feedEntry struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Paths       []string `json:"paths"`
}

// workspaceFeeds assembles configured feeds from the current site index. It
// reads the configuration through the workspace store, never the
// presentation fields that refreshPresentation replaces under h.gate.
func (h *Handler) workspaceFeeds() []feedEntry {
	config := h.currentSiteConfig()
	if config == nil {
		return []feedEntry{}
	}
	index := h.workspaceIndex()
	return feedEntriesFor(h.root, config, index)
}

// workspaceIndex returns the site index, loading metadata once when it has
// not been built yet. It may return nil.
func (h *Handler) workspaceIndex() *lsp.Index {
	snapshot, ok := h.workspace.(interface{ Snapshot() (*lsp.Index, uint64) })
	if !ok {
		return nil
	}
	index, _ := snapshot.Snapshot()
	if index == nil {
		if _, err := h.workspace.Files(); err != nil {
			return nil
		}
		index, _ = snapshot.Snapshot()
	}
	return index
}

// feedEntriesFor evaluates every configured feed filter over the index.
func feedEntriesFor(root string, siteConfig *models.Config, index *lsp.Index) []feedEntry {
	posts := make([]*models.Post, 0)
	if index != nil {
		for _, info := range index.AllPosts() {
			var post models.Post
			data, err := json.Marshal(info.Metadata)
			if err != nil || json.Unmarshal(data, &post) != nil {
				continue
			}
			// Feed filters use the same workspace-relative paths as site config.
			post.Path, post.Slug = workspaceRelativePath(root, info.Path), info.Slug
			post.Tags = append([]string(nil), getMetadataStrings(info.Metadata["tags"])...)
			title := info.Title
			post.Title = &title
			posts = append(posts, &post)
		}
	}
	feeds := make([]feedEntry, 0, len(siteConfig.Feeds))
	for i := range siteConfig.Feeds {
		config := &siteConfig.Feeds[i]
		entry := feedEntry{Slug: config.Slug, Title: config.Title, Description: config.Description, Paths: []string{}}
		matches := posts
		if config.Filter != "" {
			parsed, err := filter.Parse(config.Filter)
			if err != nil {
				continue
			}
			matches = parsed.MatchAll(posts)
		}
		for _, post := range matches {
			if post.Published && !post.Private && !post.Draft {
				entry.Paths = append(entry.Paths, post.Path)
			}
		}
		sort.Strings(entry.Paths)
		feeds = append(feeds, entry)
	}
	sort.Slice(feeds, func(i, j int) bool { return feeds[i].Title < feeds[j].Title })
	return feeds
}

func getMetadataStrings(value any) []string {
	switch values := value.(type) {
	case []string:
		return values
	case []any:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if text, ok := value.(string); ok {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}

// workspaceRelativePath returns the slash-separated path used by the file list, so
// feed membership can be compared with discovered files.
func workspaceRelativePath(root, path string) string {
	if root != "" {
		if !filepath.IsAbs(root) && filepath.IsAbs(path) {
			if absoluteRoot, err := filepath.Abs(root); err == nil {
				root = absoluteRoot
			}
		}
		if relative, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(relative, "..") {
			return filepath.ToSlash(relative)
		}
	}
	return filepath.ToSlash(path)
}
