package themes_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/themes"

	"github.com/chromedp/chromedp"
)

// TestMarkdownChecklistsBecomeInteractive_Browser checks that a rendered
// md-checklist turns interactive. The fixture uses the markup Goldmark emits:
// a plain <li> with a disabled checkbox and no task-list-item class. The old
// conditional-css.js selector required that class, so the enhancer never
// loaded. Both loaders are covered: the server-side script tag from base.html
// and the conditional-css.js runtime scan used after view-transition swaps.
func TestMarkdownChecklistsBecomeInteractive_Browser(t *testing.T) {
	browserPath := ""
	for _, candidate := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
		if path, err := exec.LookPath(candidate); err == nil {
			browserPath = path
			break
		}
	}
	if browserPath == "" {
		t.Skip("Chromium is unavailable")
	}

	const checklist = `<div class="md-checklist" data-id="deploy">
<ul>
<li><input checked="" disabled="" type="checkbox"> Back up the configuration</li>
<li><input disabled="" type="checkbox"> Run the build</li>
</ul>
</div>
<ul>
<li><input disabled="" type="checkbox"> Ordinary task list stays read-only</li>
</ul>`
	page := func(script string) string {
		return `<!doctype html><html><head><meta charset="utf-8"></head><body>
<div class="post-content">` + checklist + `</div>
<script src="` + script + `" defer></script>
</body></html>`
	}

	scripts := map[string][]byte{}
	for _, name := range []string{"js/conditional-css.js", "js/markdown-checklists.js"} {
		source, err := themes.ReadStatic(name)
		if err != nil {
			t.Fatal(err)
		}
		scripts["/"+name] = source
	}

	var fixture string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if source, ok := scripts[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "text/javascript")
			if _, writeErr := w.Write(source); writeErr != nil {
				t.Errorf("write script fixture: %v", writeErr)
			}
			return
		}
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if _, writeErr := fmt.Fprint(w, fixture); writeErr != nil {
			t.Errorf("write HTML fixture: %v", writeErr)
		}
	}))
	defer server.Close()

	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(browserPath),
		chromedp.NoFirstRun,
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
	)...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	browser, cancelTimeout := context.WithTimeout(browser, 90*time.Second)
	defer cancelTimeout()

	type checklistState struct {
		Enabled  []bool `json:"enabled"`
		Checked  []bool `json:"checked"`
		Stored   string `json:"stored"`
		Ordinary bool   `json:"ordinaryDisabled"`
	}
	const inspect = `(() => {
		const boxes = [...document.querySelectorAll(".md-checklist input[type=checkbox]")];
		return {
			enabled: boxes.map(box => !box.disabled),
			checked: boxes.map(box => box.checked),
			stored: localStorage.getItem("markata:checklist:v1:/:deploy") || "",
			ordinaryDisabled: document.querySelector(".post-content > ul input").disabled,
		};
	})()`

	for _, tc := range []struct {
		name   string
		script string
	}{
		{"server-side script tag", "/js/markdown-checklists.js"},
		{"conditional-css.js runtime scan", "/js/conditional-css.js"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture = page(tc.script)
			var got checklistState
			if err := chromedp.Do(browser,
				chromedp.Navigate(server.URL),
				evaluateVoid(`localStorage.clear()`),
				chromedp.Reload(),
				pollVoid(`[...document.querySelectorAll(".md-checklist input")].every(box => !box.disabled)`),
				evaluateVoid(`document.querySelectorAll(".md-checklist input")[1].click()`),
				evaluateInto(inspect, &got),
			); err != nil {
				t.Fatal(err)
			}
			if len(got.Enabled) != 2 || !got.Enabled[0] || !got.Enabled[1] {
				t.Fatalf("md-checklist checkboxes must be enabled: %+v", got)
			}
			if !got.Checked[0] || !got.Checked[1] {
				t.Fatalf("clicking a task must check it: %+v", got)
			}
			if got.Stored != "[true,true]" {
				t.Fatalf("checklist with data-id must persist progress, stored %q", got.Stored)
			}
			if !got.Ordinary {
				t.Fatal("task lists outside md-checklist must stay read-only")
			}
		})
	}
}
