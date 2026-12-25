package workbench

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"
	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"

	"github.com/WaylonWalker/markata/pkg/editorworkspace"
	"github.com/WaylonWalker/markata/pkg/lsp"
	"github.com/WaylonWalker/markata/pkg/models"
)

// The CMS view is the server-rendered content list at /cms. See
// spec/spec/EDITOR_CMS.md.
const (
	cmsPath           = "/cms"
	cmsNewPath        = "/cms/new"
	cmsPageSize       = 100
	cmsMaxTagOptions  = 200
	cmsMaxFolders     = 40
	cmsMaxQuery       = 200
	cmsMaxTitle       = 200
	cmsMaxFieldValue  = 600
	cmsMaxFormBytes   = 64 << 10
	cmsDefaultStarter = "builtin:blog-post"
	cmsDateLayout     = "2006-01-02"
	cmsPostParam      = "post"
	cmsStatusParam    = "status"
	cmsMaxFolderBytes = 200
	// cmsInvalidStatus marks a workspace source whose frontmatter did not load.
	cmsInvalidStatus = "invalid"
	// cmsHomeFeedKey selects a feed whose slug is empty (the site root).
	cmsHomeFeedKey = "/"
	// cmsCreatedCookie carries the path of a draft that POST /cms/new just
	// created to the page it redirects to.
	cmsCreatedCookie = "markata_cms_created"
	// cmsStarterTTL bounds how long the + New type list is reused when the
	// configuration has not changed, so new starter files appear soon.
	cmsStarterTTL = 30 * time.Second
	// fetchSiteSameOrigin is the Sec-Fetch-Site value of a same-origin request.
	fetchSiteSameOrigin = "same-origin"
)

// cmsCache keeps derived CMS data between requests. Feed membership is keyed
// by the configuration and site index snapshots (both replaced, never
// mutated, when a post or the configuration changes).
type cmsCache struct {
	mu             sync.Mutex
	feedsReady     bool
	feedsConfig    *models.Config
	feedsIndex     *lsp.Index
	feeds          cmsFeedIndex
	startersConfig *models.Config
	startersAt     time.Time
	starters       []contentTemplate
	// feedBuilds counts feed membership rebuilds, for tests.
	feedBuilds int
}

var cmsStatusLabels = map[string]string{
	editorworkspace.StatusDraft:     "Draft",
	editorworkspace.StatusPublished: "Published",
	editorworkspace.StatusScheduled: "Scheduled",
}

type cmsAssets struct {
	page   *template.Template
	css    string
	script template.JS
	csp    string
}

var loadCMSAssets = sync.OnceValues(func() (*cmsAssets, error) {
	source, err := web.ReadFile("web/cms/cms.html")
	if err != nil {
		return nil, fmt.Errorf("read CMS template: %w", err)
	}
	page, err := template.New("cms").Parse(string(source))
	if err != nil {
		return nil, fmt.Errorf("parse CMS template: %w", err)
	}
	css, err := web.ReadFile("web/cms/cms.css")
	if err != nil {
		return nil, fmt.Errorf("read CMS stylesheet: %w", err)
	}
	script, err := web.ReadFile("web/cms/cms.js")
	if err != nil {
		return nil, fmt.Errorf("read CMS script: %w", err)
	}
	sum := sha256.Sum256(script)
	csp := "default-src 'none'; style-src 'self'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) +
		"'; img-src 'self' data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'self'"
	return &cmsAssets{
		page: page,
		css:  "editor/cms/cms.css?v=" + assetVersion(css),
		// The script is a static embedded file; the CSP hash pins its exact bytes.
		script: template.JS(script), //nolint:gosec // G203: trusted embedded asset, hash-pinned by the CSP.
		csp:    csp,
	}, nil
})

// cmsFilters holds the /cms query parameters after validation.
type cmsFilters struct {
	Feed, Status, Tag, From, To, Q, Post string
	Page                                 int
}

func (f cmsFilters) values() url.Values {
	values := url.Values{}
	for _, pair := range [][2]string{{"feed", f.Feed}, {cmsStatusParam, f.Status}, {"tag", f.Tag}, {"from", f.From}, {"to", f.To}, {"q", f.Q}, {cmsPostParam, f.Post}} {
		if pair[1] != "" {
			values.Set(pair[0], pair[1])
		}
	}
	if f.Page > 1 {
		values.Set("page", strconv.Itoa(f.Page))
	}
	return values
}

// url returns the relative /cms URL for f, prefixed with base.
func (f cmsFilters) url(base string) string {
	if encoded := f.values().Encode(); encoded != "" {
		return base + "cms?" + encoded
	}
	return base + "cms"
}

type cmsPost struct {
	Path, Title, Date, DateLabel, Status, StatusLabel, Image string
	Tags                                                     []string
	SelectURL, EditURL                                       string
	Selected, Invalid                                        bool
	modified                                                 string
}

type cmsLink struct {
	Label, URL string
	Count      int
	Current    bool
}

type cmsOption struct {
	Value, Label string
	Selected     bool
}

type cmsField struct {
	Name, Value string
	List        []string
}

type cmsDetail struct {
	Post               cmsPost
	Found              bool
	Requested, BackURL string
	Image              string
	ExternalImage      string
	Fields             []cmsField
	FieldsError        string
	Feeds              []string
}

type cmsStarter struct {
	ID, Name string
	Selected bool
}

type cmsNewForm struct {
	// created is the draft path from POST /cms/new's flash cookie.
	created                    string
	Open                       bool
	Title, Type, Folder, Error string
	Starters                   []cmsStarter
	Folders                    []string
}

type cmsPage struct {
	Base, SiteTitle, CSS, Heading, Notice string
	Script                                template.JS
	Filters                               cmsFilters
	Feeds, Statuses                       []cmsLink
	FeedOptions, Tags                     []cmsOption
	Posts                                 []cmsPost
	Total, Page, Pages                    int
	PrevURL, NextURL                      string
	Detail                                *cmsDetail
	New                                   cmsNewForm
}

func isCMSRoute(routePath string) bool {
	return routePath == cmsPath || strings.HasPrefix(routePath, cmsPath+"/")
}

func (h *Handler) serveCMSRoute(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case cmsPath:
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if h.hostedAuth == nil && !localWorkspaceRequest(r) {
			http.Error(w, "local workspace access required", http.StatusForbidden)
			return
		}
		if !cmsSameOriginRequest(r) {
			// A request started by another site gets a constant page: no
			// workspace read, no view cookie, same status for every path.
			serveCMSGate(w, r)
			return
		}
		// "/" returns to the CMS view until the editor is opened again.
		h.rememberEditorView(w, r, editorViewCMS)
		created := h.takeCreatedFlash(w, r)
		h.renderCMS(w, r, "", http.StatusOK, cmsNewForm{created: created})
	case cmsPath + "/":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		location := "../cms"
		if r.URL.RawQuery != "" {
			location += "?" + r.URL.RawQuery
		}
		w.Header().Set("Location", location)
		w.WriteHeader(http.StatusPermanentRedirect)
	case cmsNewPath:
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if h.hostedAuth == nil && !localWorkspaceRequest(r) {
			http.Error(w, "local workspace access required", http.StatusForbidden)
			return
		}
		h.serveCMSNew(w, r)
	default:
		http.NotFound(w, r)
	}
}

// cmsSameOriginRequest reports whether the browser says this request came
// from the CMS's own origin or from the user (typed URL, bookmark). A missing
// Sec-Fetch-Site header (older browsers, non-browser clients) is allowed; the
// loopback and hosted-auth checks still apply.
func cmsSameOriginRequest(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", fetchSiteSameOrigin, "none":
		return true
	default:
		return false
	}
}

var cmsGatePage = template.Must(template.New("cms-gate").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>Markata CMS</title>
<link rel="icon" href="data:,">
<link rel="stylesheet" href="{{.CSS}}">
</head>
<body class="cms">
<main class="cms-gate">
<h1>Markata CMS</h1>
<p>This page was opened from another site, for example a link or a sign-in
redirect, so your content list is not shown yet.</p>
<p><a class="cms-primary cms-gate-open" href="{{.URL}}">Open the CMS</a></p>
</main>
</body>
</html>
`))

// serveCMSGate answers a cross-site /cms request. Its status, headers and
// body depend only on the request URL, never on the workspace, so a hostile
// page learns nothing from loads, errors, sizes or timing. The link repeats
// the request as a same-origin navigation.
func serveCMSGate(w http.ResponseWriter, r *http.Request) {
	assets, err := loadCMSAssets()
	if err != nil {
		http.Error(w, "CMS page unavailable", http.StatusInternalServerError)
		return
	}
	// Rebuild the link from validated filters: an echoed raw query could be
	// unsafe (and html/template would replace it).
	target := parseCMSFilters(r.URL.Query()).url("./")
	var body bytes.Buffer
	if err := cmsGatePage.Execute(&body, struct{ CSS, URL string }{assets.css, target}); err != nil {
		http.Error(w, "cannot render CMS page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", assets.csp)
	w.Header().Set("Referrer-Policy", "same-origin")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := w.Write(body.Bytes()); err != nil {
		return
	}
}

// renderCMS writes the CMS page. base prefixes every relative URL so a page
// rendered for /cms/new resolves links like one rendered for /cms.
func (h *Handler) renderCMS(w http.ResponseWriter, r *http.Request, base string, status int, form cmsNewForm) {
	assets, err := loadCMSAssets()
	if err != nil {
		http.Error(w, "CMS page unavailable", http.StatusInternalServerError)
		return
	}
	page, err := h.cmsPageData(r, base, form)
	if err != nil {
		http.Error(w, "cannot load site content: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}
	page.CSS = base + assets.css
	page.Script = assets.script
	var body bytes.Buffer
	if err := assets.page.Execute(&body, page); err != nil {
		log.Printf("render CMS page: %v", err)
		http.Error(w, "cannot render CMS page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", assets.csp)
	w.Header().Set("Referrer-Policy", "same-origin")
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := w.Write(body.Bytes()); err != nil {
		return
	}
}

func parseCMSFilters(query url.Values) cmsFilters {
	filters := cmsFilters{Feed: query.Get("feed"), Tag: query.Get("tag"), Post: query.Get(cmsPostParam), Page: 1}
	if status := query.Get(cmsStatusParam); cmsStatusLabels[status] != "" {
		filters.Status = status
	}
	for _, field := range []struct {
		name   string
		target *string
	}{{"from", &filters.From}, {"to", &filters.To}} {
		if value := query.Get(field.name); value != "" {
			if _, err := time.Parse(cmsDateLayout, value); err == nil {
				*field.target = value
			}
		}
	}
	if q := strings.TrimSpace(query.Get("q")); len(q) <= cmsMaxQuery {
		filters.Q = q
	}
	if page, err := strconv.Atoi(query.Get("page")); err == nil && page > 1 {
		filters.Page = page
	}
	return filters
}

func (h *Handler) cmsPageData(r *http.Request, base string, form cmsNewForm) (*cmsPage, error) {
	if h.workspace == nil {
		return nil, errors.New("no workspace")
	}
	files, err := h.workspace.Files()
	if err != nil && len(files) == 0 {
		return nil, err
	}
	sources, err := h.workspace.Paths()
	if err != nil {
		sources = nil
	}
	filters := parseCMSFilters(r.URL.Query())
	site := h.cmsFeeds()
	if site.members[filters.Feed] == nil {
		filters.Feed = ""
	}
	page := &cmsPage{Base: base, SiteTitle: "Markata", Filters: filters, New: form}
	if config := h.currentSiteConfig(); config != nil && strings.TrimSpace(config.Title) != "" {
		page.SiteTitle = strings.TrimSpace(config.Title)
	}

	now := time.Now()
	posts := make([]cmsPost, 0, len(sources))
	tagCounts := map[string]int{}
	folderCounts := map[string]int{}
	loaded := make(map[string]bool, len(files))
	for i := range files {
		post := cmsPostFromFile(files[i], now, base)
		loaded[post.Path] = true
		posts = append(posts, post)
		for _, tag := range post.Tags {
			tagCounts[tag]++
		}
	}
	// A source in the index that did not load has frontmatter the loader
	// rejected. List it so its author can find and fix it.
	for i := range sources {
		if !loaded[sources[i].Path] {
			posts = append(posts, cmsInvalidPost(sources[i].Path, base))
		}
	}
	for i := range posts {
		if dir := path.Dir(posts[i].Path); dir != "." {
			folderCounts[dir]++
		}
	}
	sortCMSPosts(posts)
	matching, statusCounts := filterCMSPosts(posts, filters, site)
	page.paginate(matching, filters, base)
	page.Feeds, page.FeedOptions = site.links(filters, base, len(posts))
	page.Statuses = cmsStatusLinks(filters, statusCounts, base)
	page.Heading = "All posts"
	if filters.Feed != "" {
		page.Heading = site.titles[filters.Feed]
	}
	if filters.Status != "" {
		page.Heading += " · " + cmsStatusLabels[filters.Status]
	}
	page.Tags = cmsTagOptions(tagCounts, filters.Tag)
	page.New.Folders = topKeys(folderCounts, cmsMaxFolders)
	page.New.Starters = h.cmsStarters(form.Type)
	if filters.Post != "" {
		page.Detail = h.cmsDetailPane(posts, filters, site, base)
		// Only POST /cms/new's flash cookie, never the URL, can show this
		// notice, so a link cannot make the page claim anything.
		if form.created != "" && form.created == filters.Post {
			page.Notice = "Draft created at " + form.created + ", but it is outside the site's content globs, so this list cannot show it."
			if page.Detail.Found {
				page.Notice = "Draft created. Open it in the editor to write."
			}
		}
	}
	return page, nil
}

// cmsFeedIndex holds configured feeds with their membership sets.
type cmsFeedIndex struct {
	feeds   []feedEntry
	members map[string]map[string]bool
	titles  map[string]string
}

// cmsFeedKey is the feed query value for a feed slug. The root feed has an
// empty slug, which would read as "all posts", so it uses cmsHomeFeedKey.
func cmsFeedKey(slug string) string {
	if slug == "" {
		return cmsHomeFeedKey
	}
	return slug
}

// newCMSFeedIndex keys feeds by their cmsFeedKey.
func newCMSFeedIndex(feeds []feedEntry) cmsFeedIndex {
	index := cmsFeedIndex{feeds: feeds, members: map[string]map[string]bool{}, titles: map[string]string{}}
	for _, feed := range feeds {
		set := make(map[string]bool, len(feed.Paths))
		for _, feedPath := range feed.Paths {
			set[feedPath] = true
		}
		key := cmsFeedKey(feed.Slug)
		index.members[key] = set
		index.titles[key] = cmsFeedTitle(feed)
	}
	return index
}

// cmsFeeds returns feed membership, rebuilt only when the configuration or
// the site index changed since the last request.
func (h *Handler) cmsFeeds() cmsFeedIndex {
	config := h.currentSiteConfig()
	if config == nil {
		return newCMSFeedIndex(nil)
	}
	index := h.workspaceIndex()
	h.cms.mu.Lock()
	defer h.cms.mu.Unlock()
	if h.cms.feedsReady && h.cms.feedsConfig == config && h.cms.feedsIndex == index {
		return h.cms.feeds
	}
	h.cms.feeds = newCMSFeedIndex(feedEntriesFor(h.root, config, index))
	h.cms.feedsConfig, h.cms.feedsIndex, h.cms.feedsReady = config, index, true
	h.cms.feedBuilds++
	return h.cms.feeds
}

// links returns the feeds column (with "All posts") and the feed select.
func (index cmsFeedIndex) links(filters cmsFilters, base string, total int) ([]cmsLink, []cmsOption) {
	all := filters
	all.Feed, all.Post, all.Page = "", "", 0
	links := make([]cmsLink, 0, 1+len(index.feeds))
	links = append(links, cmsLink{Label: "All posts", URL: all.url(base), Count: total, Current: filters.Feed == ""})
	options := make([]cmsOption, 0, len(index.feeds))
	for _, feed := range index.feeds {
		key := cmsFeedKey(feed.Slug)
		target := all
		target.Feed = key
		title := index.titles[key]
		links = append(links, cmsLink{Label: title, URL: target.url(base), Count: len(feed.Paths), Current: filters.Feed == key})
		options = append(options, cmsOption{Value: key, Label: title, Selected: filters.Feed == key})
	}
	return links, options
}

// feedTitles lists the titles of the feeds that include workspacePath.
func (index cmsFeedIndex) feedTitles(workspacePath string) []string {
	var titles []string
	for _, feed := range index.feeds {
		key := cmsFeedKey(feed.Slug)
		if index.members[key][workspacePath] {
			titles = append(titles, index.titles[key])
		}
	}
	return titles
}

// filterCMSPosts applies every filter. Status counts reflect every filter
// except status itself.
func filterCMSPosts(posts []cmsPost, filters cmsFilters, site cmsFeedIndex) (matching []cmsPost, counts map[string]int) {
	counts = map[string]int{}
	matching = make([]cmsPost, 0, len(posts))
	query := strings.ToLower(filters.Q)
	for i := range posts {
		post := posts[i]
		if !cmsPostInFilters(post, filters, site, query) {
			continue
		}
		counts[post.Status]++
		if filters.Status == "" || filters.Status == post.Status {
			matching = append(matching, post)
		}
	}
	return matching, counts
}

func cmsPostInFilters(post cmsPost, filters cmsFilters, site cmsFeedIndex, query string) bool {
	if filters.Feed != "" && !site.members[filters.Feed][post.Path] {
		return false
	}
	if filters.Tag != "" && !containsString(post.Tags, filters.Tag) {
		return false
	}
	if filters.From != "" || filters.To != "" {
		if post.Date == "" || (filters.From != "" && post.Date < filters.From) || (filters.To != "" && post.Date > filters.To) {
			return false
		}
	}
	return query == "" || cmsPostMatches(post, query)
}

func (page *cmsPage) paginate(matching []cmsPost, filters cmsFilters, base string) {
	page.Total = len(matching)
	page.Pages = max(1, (len(matching)+cmsPageSize-1)/cmsPageSize)
	page.Page = min(filters.Page, page.Pages)
	start := (page.Page - 1) * cmsPageSize
	page.Posts = matching[start:min(start+cmsPageSize, len(matching))]
	for i := range page.Posts {
		page.Posts[i].Selected = page.Posts[i].Path == filters.Post
	}
	if page.Page > 1 {
		previous := filters
		previous.Page = page.Page - 1
		page.PrevURL = previous.url(base)
	}
	if page.Page < page.Pages {
		next := filters
		next.Page = page.Page + 1
		page.NextURL = next.url(base)
	}
}

func cmsStatusLinks(filters cmsFilters, counts map[string]int, base string) []cmsLink {
	total := 0
	for _, count := range counts {
		total += count
	}
	links := make([]cmsLink, 0, 4)
	for _, status := range []struct{ value, label string }{{"", "All"}, {editorworkspace.StatusDraft, "Drafts"}, {editorworkspace.StatusPublished, "Published"}, {editorworkspace.StatusScheduled, "Scheduled"}} {
		target := filters
		target.Status, target.Post, target.Page = status.value, "", 0
		count := counts[status.value]
		if status.value == "" {
			count = total
		}
		links = append(links, cmsLink{Label: status.label, URL: target.url(base), Count: count, Current: filters.Status == status.value})
	}
	return links
}

// cmsDetailPane describes the selected post. Only listed workspace files are
// read; any other requested path shows "Post not found".
func (h *Handler) cmsDetailPane(posts []cmsPost, filters cmsFilters, site cmsFeedIndex, base string) *cmsDetail {
	back := filters
	back.Post = ""
	detail := &cmsDetail{Requested: filters.Post, BackURL: back.url(base)}
	for i := range posts {
		if posts[i].Path != filters.Post {
			continue
		}
		detail.Found = true
		detail.Post = posts[i]
		detail.Post.Selected = true
		detail.Image, detail.ExternalImage = cmsImageURLs(posts[i].Image)
		detail.Feeds = site.feedTitles(posts[i].Path)
		detail.Fields, detail.FieldsError = h.cmsFrontmatterFields(posts[i].Path)
		break
	}
	return detail
}

func cmsFeedTitle(feed feedEntry) string {
	if title := strings.TrimSpace(feed.Title); title != "" {
		return title
	}
	if feed.Slug == "" {
		return "Home"
	}
	return feed.Slug
}

func cmsPostFromFile(file editorworkspace.File, now time.Time, base string) cmsPost {
	post := cmsPost{Path: file.Path, Date: file.Date, Image: file.Image, Tags: file.Tags, modified: file.Modified}
	if file.Title != nil && strings.TrimSpace(*file.Title) != "" {
		post.Title = strings.TrimSpace(*file.Title)
	} else {
		post.Title = path.Base(file.Path)
	}
	post.Status = file.PublicationStatus(now)
	post.StatusLabel = cmsStatusLabels[post.Status]
	if parsed, err := time.Parse(cmsDateLayout, file.Date); err == nil {
		post.DateLabel = parsed.Format("Jan 2, 2006")
	} else {
		post.DateLabel = file.Date
	}
	post.SelectURL = base + "cms?" + url.Values{cmsPostParam: {file.Path}}.Encode()
	post.EditURL = base + editURL(file.Path)
	return post
}

// cmsInvalidPost lists a source whose frontmatter did not load.
func cmsInvalidPost(workspacePath, base string) cmsPost {
	return cmsPost{
		Path: workspacePath, Title: path.Base(workspacePath), Status: cmsInvalidStatus,
		StatusLabel: "Invalid frontmatter", Invalid: true,
		SelectURL: base + "cms?" + url.Values{cmsPostParam: {workspacePath}}.Encode(),
		EditURL:   base + editURL(workspacePath),
	}
}

// editURL returns the relative editor URL for a workspace path, with each
// path segment percent-encoded.
func editURL(workspacePath string) string {
	return (&url.URL{Path: "edit/" + workspacePath}).EscapedPath()
}

func sortCMSPosts(posts []cmsPost) {
	sort.SliceStable(posts, func(i, j int) bool {
		a, b := posts[i], posts[j]
		if (a.Date == "") != (b.Date == "") {
			return a.Date != ""
		}
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		if a.modified != b.modified {
			return a.modified > b.modified
		}
		return a.Path < b.Path
	})
}

func cmsPostMatches(post cmsPost, query string) bool {
	if strings.Contains(strings.ToLower(post.Title), query) || strings.Contains(strings.ToLower(post.Path), query) {
		return true
	}
	for _, tag := range post.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func cmsTagOptions(counts map[string]int, selected string) []cmsOption {
	tags := topKeys(counts, cmsMaxTagOptions)
	if selected != "" && !containsString(tags, selected) {
		tags = append(tags, selected)
	}
	sort.Strings(tags)
	options := make([]cmsOption, 0, len(tags))
	for _, tag := range tags {
		options = append(options, cmsOption{Value: tag, Label: fmt.Sprintf("%s (%d)", tag, counts[tag]), Selected: tag == selected})
	}
	return options
}

// topKeys returns at most limit keys, most frequent first, then by name.
func topKeys(counts map[string]int, limit int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > limit {
		keys = keys[:limit]
	}
	return keys
}

// cmsImageURLs splits a cover image into a same-origin URL, shown inline,
// and an external HTTPS URL, offered only as a link so that opening the
// details pane never fetches from another host. Other schemes are dropped.
func cmsImageURLs(raw string) (local, external string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil {
		return "", ""
	}
	switch {
	case parsed.Scheme == secureScheme && parsed.Host != "":
		return "", parsed.String()
	case parsed.Scheme == "" && parsed.Host == "" && strings.HasPrefix(parsed.Path, "/images/"):
		return parsed.String(), ""
	default:
		return "", ""
	}
}

// cmsFrontmatterFields reads a post's frontmatter with the same parser as
// POST /workspace/frontmatter/inspect.
func (h *Handler) cmsFrontmatterFields(workspacePath string) (fields []cmsField, problem string) {
	source, err := h.workspace.Read(workspacePath)
	if err != nil {
		return nil, "Cannot read this post."
	}
	_, document, err := frontmatterDocument(source)
	if err != nil {
		return nil, err.Error()
	}
	properties, err := frontmatterProperties(document)
	if err != nil {
		return nil, err.Error()
	}
	fields = make([]cmsField, 0, len(properties))
	for _, property := range properties {
		field := cmsField{Name: property.Name}
		switch value := property.Value.(type) {
		case nil:
			field.Value = "(empty)"
		case string:
			field.Value = value
		case []any:
			for _, item := range value {
				field.List = append(field.List, truncateCMSValue(cmsScalar(item)))
			}
			if len(field.List) == 0 {
				field.Value = "(empty list)"
			}
		default:
			field.Value = cmsScalar(value)
		}
		field.Value = truncateCMSValue(field.Value)
		fields = append(fields, field)
	}
	return fields, ""
}

func cmsScalar(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case nil:
		return ""
	case bool, int, int64, uint64, float64:
		return fmt.Sprint(typed)
	case time.Time:
		return typed.Format(time.RFC3339)
	}
	if encoded, err := json.Marshal(value); err == nil {
		return string(encoded)
	}
	return fmt.Sprint(value)
}

func truncateCMSValue(value string) string {
	if len(value) <= cmsMaxFieldValue {
		return value
	}
	cut := cmsMaxFieldValue
	for cut > 0 && !utf8RuneStart(value[cut]) {
		cut--
	}
	return value[:cut] + "…"
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }

// cmsStarters lists content starters for the + New form.
func (h *Handler) cmsStarters(selected string) []cmsStarter {
	templates, err := h.cmsStarterList()
	if err != nil {
		return nil
	}
	if selected == "" || !hasStarter(templates, selected) {
		selected = cmsDefaultStarter
		if !hasStarter(templates, selected) && len(templates) > 0 {
			selected = templates[0].ID
		}
	}
	starters := make([]cmsStarter, 0, len(templates))
	for i := range templates {
		starters = append(starters, cmsStarter{ID: templates[i].ID, Name: templates[i].Name, Selected: templates[i].ID == selected})
	}
	return starters
}

func hasStarter(templates []contentTemplate, id string) bool {
	for i := range templates {
		if templates[i].ID == id {
			return true
		}
	}
	return false
}

// cmsStarterList returns starters for the type select. It never takes the
// preview render gate; it reuses the list while the configuration is
// unchanged, for at most cmsStarterTTL.
func (h *Handler) cmsStarterList() ([]contentTemplate, error) {
	config := h.currentSiteConfig()
	h.cms.mu.Lock()
	defer h.cms.mu.Unlock()
	if h.cms.starters != nil && h.cms.startersConfig == config && time.Since(h.cms.startersAt) < cmsStarterTTL {
		return h.cms.starters, nil
	}
	templates, err := contentTemplatesFor(h.root, config)
	if err != nil {
		return nil, err
	}
	h.cms.starters, h.cms.startersConfig, h.cms.startersAt = templates, config, time.Now()
	return templates, nil
}

// serveCMSNew creates a draft from a plain HTML form post. It uses the same
// same-origin check as the workbench's other POST endpoints.
func (h *Handler) serveCMSNew(w http.ResponseWriter, r *http.Request) {
	if !h.sameOriginWorkspaceMutation(r) {
		http.Error(w, "same-origin form posts are required", http.StatusForbidden)
		return
	}
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/x-www-form-urlencoded" {
		http.Error(w, "send an HTML form (application/x-www-form-urlencoded)", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, cmsMaxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "cannot read the new draft form", http.StatusBadRequest)
		return
	}
	form := cmsNewForm{
		Open:   true,
		Title:  strings.TrimSpace(r.PostForm.Get("title")),
		Type:   r.PostForm.Get("type"),
		Folder: strings.TrimSpace(r.PostForm.Get("folder")),
	}
	// The page below is rendered for /cms/new; its links resolve from /cms/.
	const base = "../"
	// Form values must not filter the re-rendered list.
	r.URL.RawQuery = ""
	config := h.currentSiteConfig()
	// Creating a draft needs current starter sources and numbers: no cache.
	templates, err := contentTemplatesFor(h.root, config)
	if err != nil {
		form.Error = "Cannot load content types: " + err.Error()
		h.renderCMS(w, r, base, http.StatusUnprocessableEntity, form)
		return
	}
	workspacePath, source, err := h.cmsDraft(templates, form, time.Now(), h.cmsFolderRules(config))
	if err != nil {
		status := http.StatusUnprocessableEntity
		var formErr cmsFormError
		if errors.As(err, &formErr) {
			status = formErr.status
		}
		form.Error = err.Error()
		h.renderCMS(w, r, base, status, form)
		return
	}
	h.workspaceWriteMu.Lock()
	err = h.workspace.Create(workspacePath, source)
	h.workspaceWriteMu.Unlock()
	if err != nil {
		form.Error = "Cannot create " + workspacePath + ": " + err.Error()
		h.renderCMS(w, r, base, http.StatusUnprocessableEntity, form)
		return
	}
	h.setCreatedFlash(w, r, workspacePath)
	target := url.Values{cmsStatusParam: {editorworkspace.StatusDraft}, cmsPostParam: {workspacePath}}
	w.Header().Set("Location", base+"cms?"+target.Encode())
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusSeeOther)
}

// cmsFormError is a message for the author, shown above the + New form.
type cmsFormError struct {
	status  int
	message string
}

func (e cmsFormError) Error() string { return e.message }

// cmsDraft validates the form and builds the new draft's path and source.
func (h *Handler) cmsDraft(templates []contentTemplate, form cmsNewForm, now time.Time, rules cmsFolderRules) (workspacePath, source string, err error) {
	if form.Title == "" {
		return "", "", cmsFormError{http.StatusBadRequest, "Enter a title for the new draft."}
	}
	// Characters, not bytes: the form's maxlength counts characters too.
	if utf8.RuneCountInString(form.Title) > cmsMaxTitle || strings.ContainsAny(form.Title, "\r\n") {
		return "", "", cmsFormError{http.StatusBadRequest, "Use a single-line title of at most 200 characters."}
	}
	id := form.Type
	if id == "" {
		id = cmsDefaultStarter
		if !hasStarter(templates, id) && len(templates) > 0 {
			id = templates[0].ID
		}
	}
	var starter *contentTemplate
	for i := range templates {
		if templates[i].ID == id {
			starter = &templates[i]
			break
		}
	}
	if starter == nil {
		return "", "", cmsFormError{http.StatusBadRequest, "Choose a content type."}
	}
	starterFolder := strings.Trim(strings.ReplaceAll(starter.Directory, `\`, "/"), "/")
	folder := strings.Trim(strings.ReplaceAll(form.Folder, `\`, "/"), "/")
	if folder == "" {
		folder = starterFolder
	}
	if folder == "" {
		folder = "."
	}
	if len(form.Folder) > cmsMaxFolderBytes || !cmsSafeFolder(folder) {
		return "", "", cmsFormError{http.StatusBadRequest, "Use a folder inside the site, without hidden (dot) folders."}
	}
	folder = path.Clean(folder)
	slug := cmsSlug(form.Title)
	if slug == "" {
		// Titles without Latin letters or digits (for example CJK) still need
		// a safe file name.
		slug = "post-" + now.Format("20060102-150405")
	}
	if !rules.allows(folder, starterFolder, slug) {
		return "", "", cmsFormError{http.StatusBadRequest, "Choose a folder that already has posts, or one the site's content globs include."}
	}
	filename := slug
	if starter.FilenameMode == contentFilenameModeNumbered && validNumberPrefix(starter.NumberPrefix) {
		next, numberErr := nextContentNumber(h.root, filepath.FromSlash(folder), starter.NumberPrefix)
		if numberErr != nil {
			return "", "", cmsFormError{http.StatusUnprocessableEntity, "Cannot number the new draft: " + numberErr.Error()}
		}
		filename = fmt.Sprintf("%s-%d", starter.NumberPrefix, next)
	}
	workspacePath = path.Join(folder, filename+".md")
	source, err = cmsDraftSource(starter.Source, form.Title, slug, now)
	if err != nil {
		return "", "", cmsFormError{http.StatusUnprocessableEntity, "Cannot prepare the " + starter.Name + " starter: " + err.Error()}
	}
	return workspacePath, source, nil
}

// cmsSafeFolder accepts a relative slash path inside the site without
// empty, dot or hidden (".git") segments. "." is the site root.
func cmsSafeFolder(folder string) bool {
	if folder == "." {
		return true
	}
	if !safeStarterOutputDirectory(filepath.FromSlash(folder)) || strings.ContainsAny(folder, ":\x00") {
		return false
	}
	for _, segment := range strings.Split(folder, "/") {
		if segment == "" || strings.HasPrefix(segment, ".") {
			return false
		}
	}
	return true
}

// cmsFolderRules lists where + New may write: folders that already hold
// workspace sources, the chosen starter's own folder, and any folder whose
// new file the site's content globs match.
type cmsFolderRules struct {
	known    map[string]bool
	patterns []string
}

func (h *Handler) cmsFolderRules(config *models.Config) cmsFolderRules {
	rules := cmsFolderRules{known: map[string]bool{}}
	if sources, err := h.workspace.Paths(); err == nil {
		for i := range sources {
			rules.known[path.Dir(sources[i].Path)] = true
		}
	}
	if config != nil {
		rules.patterns = append(rules.patterns, config.GlobConfig.Patterns...)
	}
	return rules
}

func (rules cmsFolderRules) allows(folder, starterFolder, slug string) bool {
	if rules.known[folder] || (starterFolder != "" && folder == path.Clean(starterFolder)) {
		return true
	}
	candidate := path.Join(folder, slug+".md")
	for _, pattern := range rules.patterns {
		if doublestar.MatchUnvalidated(filepath.ToSlash(pattern), candidate) {
			return true
		}
	}
	return false
}

// setCreatedFlash tells the next GET /cms which draft POST /cms/new created.
func (h *Handler) setCreatedFlash(w http.ResponseWriter, r *http.Request, workspacePath string) {
	//nolint:gosec // G124: Secure is set whenever the origin is HTTPS.
	http.SetCookie(w, &http.Cookie{
		Name: cmsCreatedCookie, Value: base64.RawURLEncoding.EncodeToString([]byte(workspacePath)), Path: "/", MaxAge: 120,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.hostedAuth != nil || r.TLS != nil,
	})
}

// takeCreatedFlash returns and clears the created-draft flash cookie.
func (h *Handler) takeCreatedFlash(w http.ResponseWriter, r *http.Request) string {
	cookie, err := r.Cookie(cmsCreatedCookie)
	if err != nil {
		return ""
	}
	//nolint:gosec // G124: Secure is set whenever the origin is HTTPS.
	http.SetCookie(w, &http.Cookie{
		Name: cmsCreatedCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.hostedAuth != nil || r.TLS != nil,
	})
	decoded, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return ""
	}
	return string(decoded)
}

// cmsDraftSource expands a content starter and marks it as an unpublished
// draft. Frontmatter values are YAML-encoded; the title never reaches YAML as
// raw text.
func cmsDraftSource(starter, title, slug string, now time.Time) (string, error) {
	date := now.Format(cmsDateLayout)
	datetime := now.UTC().Format(time.RFC3339)
	// In frontmatter, placeholders take YAML-safe values first; the real title
	// is then written as an encoded property.
	safe := strings.NewReplacer("{{title}}", slug, "{{slug}}", slug, "{{date}}", date, "{{datetime}}", datetime)
	body := strings.NewReplacer("{{title}}", title, "{{slug}}", slug, "{{date}}", date, "{{datetime}}", datetime)
	source := body.Replace(starter)
	if match := newPostFrontmatterPattern.FindStringIndex(starter); match != nil {
		source = safe.Replace(starter[:match[1]]) + body.Replace(starter[match[1]:])
	}
	source, err := replaceFrontmatterProperty(source, "title", title, false)
	if err != nil {
		return "", err
	}
	_, document, err := frontmatterDocument(source)
	if err != nil {
		return "", err
	}
	properties, err := frontmatterProperties(document)
	if err != nil {
		return "", err
	}
	hasDate := false
	for _, property := range properties {
		if property.Name == "date" && property.Value != nil && fmt.Sprint(property.Value) != "" {
			hasDate = true
		}
	}
	if !hasDate {
		dateNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: date}
		if source, err = replaceFrontmatterProperty(source, "date", dateNode, false); err != nil {
			return "", err
		}
	}
	return replaceFrontmatterProperty(source, "published", false, false)
}

// cmsSlug lowercases the title, removes accents, and joins ASCII letters and
// digits with hyphens.
func cmsSlug(title string) string {
	var slug strings.Builder
	separator := false
	for _, r := range norm.NFKD.String(strings.ToLower(title)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if separator && slug.Len() > 0 {
				slug.WriteByte('-')
			}
			slug.WriteRune(r)
			separator = false
		default:
			separator = true
		}
		if slug.Len() >= 80 {
			break
		}
	}
	return strings.Trim(slug.String(), "-")
}
