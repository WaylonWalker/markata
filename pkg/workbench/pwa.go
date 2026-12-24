package workbench

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

const (
	pwaImageType           = "image/png"
	rasterLargeIconPath    = "/pwa-icon-512.png"
	pwaSharePhotosField    = "images"
	pwaShareDocumentsField = "documents"
	pwaGalleryFlagTrue     = "true"
	pwaShareTargetPath     = "/share-target"
	pwaShareHandoffPath    = "/share-target-handoff.js"
	pwaShareTitleField     = "share_title"
	pwaShareTextField      = "share_text"
	pwaShareURLField       = "share_url"
	pwaShareErrorField     = "share_error"

	// Server fallback limits; file bytes are discarded.
	pwaShareFallbackMaxTitle = 2048
	pwaShareFallbackMaxText  = 8192
	pwaShareFallbackMaxURL   = 4096
	pwaShareFallbackFilesMsg = "Photos and files need the installed editor's share helper. Open the editor once, then share again."
	pwaShareFallbackReadMsg  = "The shared content could not be read. Open the editor once, then share again."
)

// pwaShareFallbackMaxBody bounds the server fallback's streamed body. It
// covers the service worker's 48 MiB photo budget plus multipart overhead.
var pwaShareFallbackMaxBody int64 = 50 << 20

// Accept lists for the manifest's params.files entries. The service worker
// enforces the same types; keep them in sync with pwaServiceWorkerBytes.
var (
	pwaShareImageAccept = []string{
		"image/png", "image/jpeg", "image/gif", "image/webp",
		".png", ".jpg", ".jpeg", ".gif", ".webp",
	}
	pwaShareDocumentAccept = []string{
		"text/markdown", "text/x-markdown", "text/plain",
		".md", ".markdown", ".txt",
	}
)

var pwaIconBytes = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">
  <rect width="512" height="512" rx="112" fill="#0f172a"/>
  <rect x="44" y="44" width="424" height="424" rx="84" fill="none" stroke="#f59e0b" stroke-width="20"/>
  <path d="M144 352V160h44l68 104 68-104h44v192h-44V230l-56 84h-24l-56-84v122z" fill="#f8fafc"/>
</svg>
`)

// Raster icons back up the SVG to satisfy Chromium's installability checks.
var (
	pwaRasterOnce  sync.Once
	pwaRasterIcons map[int][]byte
)

type pwaPoint struct{ x, y float64 }

func pwaRounded(x, y, left, top, right, bottom, radius float64) bool {
	if x < left || x > right || y < top || y > bottom {
		return false
	}
	cx := math.Max(left+radius, math.Min(right-radius, x))
	cy := math.Max(top+radius, math.Min(bottom-radius, y))
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= radius*radius
}

func pwaPolygon(x, y float64, p []pwaPoint) bool {
	inside := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		a, b := p[i], p[j]
		if (a.y > y) != (b.y > y) && x < (b.x-a.x)*(y-a.y)/(b.y-a.y)+a.x {
			inside = !inside
		}
	}
	return inside
}

func pwaRasterPNG(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	navy := color.RGBA{15, 23, 42, 255}
	gold := color.RGBA{245, 158, 11, 255}
	white := color.RGBA{248, 250, 252, 255}
	glyph := []pwaPoint{
		{144, 352}, {144, 160}, {188, 160}, {256, 264},
		{324, 160}, {368, 160}, {368, 352}, {324, 352},
		{324, 230}, {268, 314}, {244, 314}, {188, 230}, {188, 352},
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			sx := (float64(x) + .5) * 512 / float64(size)
			sy := (float64(y) + .5) * 512 / float64(size)
			c := navy
			if pwaRounded(sx, sy, 44, 44, 468, 468, 84) && !pwaRounded(sx, sy, 64, 64, 448, 448, 64) {
				c = gold
			}
			if pwaPolygon(sx, sy, glyph) {
				c = white
			}
			img.SetRGBA(x, y, c)
		}
	}
	var encoded bytes.Buffer
	if png.Encode(&encoded, img) != nil {
		return nil
	}
	return encoded.Bytes()
}

func (h *Handler) handlePWARasterIcon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pwaRasterOnce.Do(func() {
		pwaRasterIcons = map[int][]byte{192: pwaRasterPNG(192), 512: pwaRasterPNG(512)}
	})
	size := 192
	if r.URL.Path == rasterLargeIconPath {
		size = 512
	}
	data := pwaRasterIcons[size]
	if len(data) == 0 {
		http.Error(w, "cannot generate PWA icon", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", pwaImageType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if r.Method == http.MethodGet {
		if _, err := w.Write(data); err != nil {
			return
		}
	}
}

var pwaServiceWorkerBytes = []byte(`// Markata Web Share Target. POST bodies never reach the workspace server:
// stage shares temporarily in this origin's IndexedDB and redirect to the
// editor, which asks the user to review/save using its existing guarded API.
const SHARE_DB = 'markata-share-captures-v1';
const SHARE_STORE = 'captures';
const MAX_FILES = 8;
const MAX_IMAGE = 15 * 1024 * 1024;
const MAX_TOTAL = 48 * 1024 * 1024;
const MAX_DOCUMENT = 200000;
const SHARE_TTL = 24 * 60 * 60 * 1000;
const IMAGE_TYPES = {png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg',
  gif: 'image/gif', webp: 'image/webp'};
const DOCUMENT_TYPES = {md: 'text/markdown', markdown: 'text/markdown', txt: 'text/plain'};

function openShareDatabase() {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(SHARE_DB, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(SHARE_STORE, { keyPath: 'id' });
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function stageShare(capture) {
  const db = await openShareDatabase();
  try {
    await new Promise((resolve, reject) => {
      const tx = db.transaction(SHARE_STORE, 'readwrite');
      const store = tx.objectStore(SHARE_STORE);
      // Cleanup expired captures during every share; canceled previews
      // should not keep private photos in browser storage forever.
      const cursor = store.openCursor();
      cursor.onsuccess = () => {
        const item = cursor.result;
        if (!item) return;
        if (!item.value?.createdAt || Date.now() - item.value.createdAt > SHARE_TTL) {
          item.delete();
        }
        item.continue();
      };
      store.put(capture);
      tx.oncomplete = resolve;
      tx.onerror = () => reject(tx.error);
      tx.onabort = () => reject(tx.error || Error('Cannot stage shared content'));
    });
  } finally {
    db.close();
  }
}

function suffix(file) {
  return String(file.name || '').split('.').pop().toLowerCase();
}
// Some Android providers omit File.type or report nonstandard JPEG types;
// normalize them so the editor's save route sees a supported type.
function imageType(file) {
  let type = String(file.type || '').toLowerCase();
  if (type === 'image/jpg' || type === 'image/pjpeg') type = 'image/jpeg';
  if (Object.values(IMAGE_TYPES).includes(type)) return type;
  return type && type !== 'application/octet-stream' ? '' : (IMAGE_TYPES[suffix(file)] || '');
}
function documentType(file) {
  const type = String(file.type || '').toLowerCase().split(';')[0];
  if (['text/markdown', 'text/x-markdown', 'text/plain'].includes(type)) return type;
  return type && type !== 'application/octet-stream' ? '' : (DOCUMENT_TYPES[suffix(file)] || '');
}

// Shown only when the post-share redirect cannot reach the editor. The share
// is already in IndexedDB; the editor reopens it on its next start.
const OFFLINE_SHARE_PAGE = '<!doctype html><meta charset="utf-8">' +
  '<meta name="viewport" content="width=device-width,initial-scale=1">' +
  '<title>Share saved</title>' +
  '<style>body{font:16px system-ui,sans-serif;margin:0;padding:24px;background:#0f172a;color:#f8fafc}' +
  'main{max-width:32rem;margin:10vh auto}a{color:#f59e0b}</style>' +
  '<main><h1>Share saved on this device</h1>' +
  '<p>The editor cannot be reached right now. Your share is kept in this browser for 24 hours.</p>' +
  '<p>When you are back online, open the editor. It opens the share so you can review and save it.</p>' +
  '<p><a href="">Try again</a></p></main>';

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  if (url.origin !== self.location.origin) return;
  if (url.pathname === '/' && event.request.method === 'GET'
      && event.request.mode === 'navigate' && url.searchParams.has('share_id')) {
    event.respondWith(fetch(event.request).catch(() => new Response(OFFLINE_SHARE_PAGE, {
      status: 503, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store' },
    })));
    return;
  }
  if (url.pathname === '/share-target' && event.request.method === 'POST') {
    event.respondWith((async () => {
      try {
        const form = await event.request.formData();
        const files = [...form.getAll('images'), ...form.getAll('documents')]
          .filter((item) => item instanceof File && item.size);
        if (files.length > MAX_FILES) throw Error('Share a maximum of 8 files at once');
        const photos = [];
        const documents = [];
        for (const file of files) {
          const type = imageType(file);
          if (type) photos.push(file.type === type ? file : new File([file], file.name || 'shared-photo', { type }));
          else if (documentType(file)) documents.push(file);
          else throw Error('Only PNG, JPEG, GIF, and WebP photos or Markdown and text files are supported');
        }
        const size = photos.reduce((sum, photo) => sum + photo.size, 0);
        if (size > MAX_TOTAL || photos.some((photo) => photo.size > MAX_IMAGE)) {
          throw Error('Each photo must be 15 MiB or less; 48 MiB total');
        }
        if (documents.length > 1) throw Error('Share one Markdown or text file at a time');
        if (documents.some((file) => file.size > MAX_DOCUMENT)) {
          throw Error('Markdown and text files must be 200,000 bytes or less');
        }
        const sharedDocuments = [];
        for (const file of documents) {
          sharedDocuments.push({ name: String(file.name || '').slice(0, 255), text: await file.text() });
        }
        const id = crypto.randomUUID();
        await stageShare({
          id, createdAt: Date.now(),
          title: String(form.get('share_title') || '').slice(0, 2048),
          text: String(form.get('share_text') || '').slice(0, 200000),
          url: String(form.get('share_url') || '').slice(0, 4096),
          files: photos,
          documents: sharedDocuments,
        });
        if (event.request.mode === 'navigate') {
          return Response.redirect(new URL('/?share_id=' + encodeURIComponent(id), self.location.origin).href, 303);
        }
        return new Response(JSON.stringify({ share_id: id }), {
          status: 201, headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
        });
      } catch (error) {
        const message = error instanceof Error ? error.message : 'Could not receive shared content';
        if (event.request.mode === 'navigate') {
          return Response.redirect(new URL('/?share_error=' + encodeURIComponent(message), self.location.origin).href, 303);
        }
        return new Response(JSON.stringify({ error: message }), {
          status: 400, headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
        });
      }
    })());
  }
  // Other requests go directly to the network; no GET interception.
  // This keeps editor APIs responsive and makes browser request routing reliable.
});
`)

type pwaIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

type pwaShortcut struct {
	Name        string `json:"name"`
	ShortName   string `json:"short_name"`
	Description string `json:"description"`
	URL         string `json:"url"`
}

type pwaShareTargetParams struct {
	Title string               `json:"title"`
	Text  string               `json:"text"`
	URL   string               `json:"url"`
	Files []pwaShareTargetFile `json:"files"`
}

type pwaShareTargetFile struct {
	Name   string   `json:"name"`
	Accept []string `json:"accept"`
}

type pwaShareTarget struct {
	Action  string               `json:"action"`
	Method  string               `json:"method"`
	Enctype string               `json:"enctype"`
	Params  pwaShareTargetParams `json:"params"`
}

type pwaManifest struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	Description     string         `json:"description"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	BackgroundColor string         `json:"background_color"`
	ThemeColor      string         `json:"theme_color"`
	Icons           []pwaIcon      `json:"icons"`
	Shortcuts       []pwaShortcut  `json:"shortcuts"`
	ShareTarget     pwaShareTarget `json:"share_target"`
}

func (h *Handler) handlePWAManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	siteName := "Markata Editor"
	shortName := "Markata"
	if h.siteConfig != nil && strings.TrimSpace(h.siteConfig.Title) != "" {
		title := strings.TrimSpace(h.siteConfig.Title)
		siteName = title + " Editor"
		if len(title) <= 14 {
			shortName = title
		}
	}
	manifest := pwaManifest{
		ID:              "/",
		Name:            siteName,
		ShortName:       shortName,
		Description:     "Mobile-first Markdown CMS and live editor for Markata sites",
		StartURL:        "/",
		Scope:           "/",
		Display:         "standalone",
		BackgroundColor: "#0f172a",
		ThemeColor:      "#0f172a",
		Icons: []pwaIcon{
			{Src: "/pwa-icon-192.png", Sizes: "192x192", Type: pwaImageType, Purpose: "any"},
			{Src: rasterLargeIconPath, Sizes: "512x512", Type: pwaImageType, Purpose: "any"},
			{Src: rasterLargeIconPath, Sizes: "512x512", Type: pwaImageType, Purpose: "maskable"},
			{Src: "/pwa-icon.svg", Sizes: "any", Type: "image/svg+xml", Purpose: "any"},
		},
		Shortcuts: []pwaShortcut{
			{
				Name:        "Today's Daily Note",
				ShortName:   "Daily",
				Description: "Open or create today's daily note",
				URL:         "/?flow=daily",
			},
			{
				Name:        "Quick Note",
				ShortName:   "Quick Note",
				Description: "Capture a quick thought or link",
				URL:         "/?flow=quick",
			},
			{
				Name:        "New Post",
				ShortName:   "New Post",
				Description: "Start a new post from a template",
				URL:         "/?flow=new",
			},
		},
		ShareTarget: pwaShareTarget{
			Action:  pwaShareTargetPath,
			Method:  "POST",
			Enctype: "multipart/form-data",
			Params: pwaShareTargetParams{
				Files: []pwaShareTargetFile{
					{Name: pwaSharePhotosField, Accept: pwaShareImageAccept},
					{Name: pwaShareDocumentsField, Accept: pwaShareDocumentAccept},
				},
				Title: pwaShareTitleField,
				Text:  pwaShareTextField,
				URL:   pwaShareURLField,
			},
		},
	}
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if err := json.NewEncoder(w).Encode(manifest); err != nil {
		return
	}
}

func (h *Handler) handlePWAServiceWorker(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/")
	if _, err := w.Write(pwaServiceWorkerBytes); err != nil {
		return
	}
}

func (h *Handler) handlePWAIcon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if _, err := w.Write(pwaIconBytes); err != nil {
		return
	}
}

// pwaShareHandoffScript stages a fallback share in the same IndexedDB store
// the service worker uses, then opens it by ID. Shared text never travels in
// a URL, so it cannot overflow proxy header limits or reach access logs.
var pwaShareHandoffScript = []byte(`(() => {
  'use strict';
  const STORE = 'captures';
  const fail = () => location.replace('/?share_error=' + encodeURIComponent(
    'This browser could not keep the share. Open the editor once, then share again.'));
  let share;
  try { share = JSON.parse(document.getElementById('markata-share').textContent); } catch { fail(); return; }
  const id = crypto.randomUUID();
  const request = indexedDB.open('markata-share-captures-v1', 1);
  request.onupgradeneeded = () => request.result.createObjectStore(STORE, { keyPath: 'id' });
  request.onerror = fail;
  request.onsuccess = () => {
    const db = request.result;
    const tx = db.transaction(STORE, 'readwrite');
    tx.objectStore(STORE).put({
      id, createdAt: Date.now(), title: share.title || '', text: share.text || '',
      url: share.url || '', notice: share.notice || '', files: [], documents: [],
    });
    tx.oncomplete = () => { db.close(); location.replace('/?share_id=' + encodeURIComponent(id)); };
    tx.onerror = tx.onabort = () => { db.close(); fail(); };
  };
})();
`)

type pwaShareHandoff struct {
	Title  string `json:"title"`
	Text   string `json:"text"`
	URL    string `json:"url"`
	Notice string `json:"notice,omitempty"`
}

// handleShareTargetFallback receives a Web Share Target POST that no service
// worker intercepted, for example after site data was cleared while the
// installed app remained. It never writes to the workspace. It returns a
// small same-origin page whose script stages the bounded text fields in the
// browser and opens them in the Quick Note dialog; file bytes are discarded.
func (h *Handler) handleShareTargetFallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	fields := url.Values{}
	hadFiles, readErr := readShareTargetFields(http.MaxBytesReader(w, r.Body, pwaShareFallbackMaxBody), r.Header.Get("Content-Type"), fields)
	share := pwaShareHandoff{
		Title: fields.Get(pwaShareTitleField),
		Text:  fields.Get(pwaShareTextField),
		URL:   fields.Get(pwaShareURLField),
	}
	switch {
	case readErr != nil:
		share.Notice = pwaShareFallbackReadMsg
	case hadFiles:
		share.Notice = pwaShareFallbackFilesMsg
	}
	// json.Marshal escapes <, > and &, so the data block cannot close its
	// script element. The block is data, not script, under any CSP.
	data, err := json.Marshal(share)
	if err != nil {
		http.Error(w, "cannot encode share", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; script-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	var page bytes.Buffer
	page.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width,initial-scale=1"><title>Opening share…</title></head>` +
		`<body><p>Opening the share in the editor…</p>` +
		`<noscript><p>Turn on JavaScript to receive shares.</p></noscript>` +
		`<script type="application/json" id="markata-share">`)
	page.Write(data)
	page.WriteString(`</script><script src="` + pwaShareHandoffPath + `"></script></body></html>`)
	if _, err := w.Write(page.Bytes()); err != nil {
		return
	}
}

func (h *Handler) handlePWAShareHandoff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodGet {
		if _, err := w.Write(pwaShareHandoffScript); err != nil {
			return
		}
	}
}

// readShareTargetFields streams a multipart share body into fields, keeping
// only the bounded title, text and URL fields. It reports whether any file
// part was present.
func readShareTargetFields(body io.Reader, contentType string, fields url.Values) (bool, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return false, errors.New("share target requires multipart/form-data")
	}
	limits := map[string]int{
		pwaShareTitleField: pwaShareFallbackMaxTitle,
		pwaShareTextField:  pwaShareFallbackMaxText,
		pwaShareURLField:   pwaShareFallbackMaxURL,
	}
	reader := multipart.NewReader(body, params["boundary"])
	hadFiles := false
	for {
		part, partErr := reader.NextPart()
		if errors.Is(partErr, io.EOF) {
			return hadFiles, nil
		}
		if partErr != nil {
			return hadFiles, partErr
		}
		name := part.FormName()
		limit, wanted := limits[name]
		if part.FileName() != "" || !wanted {
			hadFiles = hadFiles || part.FileName() != ""
			if _, err := io.Copy(io.Discard, part); err != nil {
				return hadFiles, err
			}
			continue
		}
		value, err := io.ReadAll(io.LimitReader(part, int64(limit)+1))
		if err != nil {
			return hadFiles, err
		}
		if len(value) > limit {
			value = value[:limit]
			// Drain the remainder so the next part can be read.
			if _, err := io.Copy(io.Discard, part); err != nil {
				return hadFiles, err
			}
		}
		if text := strings.TrimSpace(strings.ToValidUTF8(string(value), "")); text != "" && fields.Get(name) == "" {
			fields.Set(name, text)
		}
	}
}
