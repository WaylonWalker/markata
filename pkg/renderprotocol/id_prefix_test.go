package renderprotocol

import (
	"reflect"
	"strings"
	"testing"
)

// TestIDPrefix_PerRequestWithoutCacheChurn checks that id_prefix applies to
// one request only and shares the warm parser of requests without it.
func TestIDPrefix_PerRequestWithoutCacheChurn(t *testing.T) {
	source := "## Heading\n\nNote[^1].\n\n[^1]: Text.\n"
	state := &session{}
	for _, prefix := range []string{"a-", "b-", "", "a-"} {
		req, err := DecodeRequest([]byte(`{"id":"r","op":"render","source":` +
			`"## Heading\n\nNote[^1].\n\n[^1]: Text.\n","options":{"id_prefix":"` + prefix + `"}}`))
		if err != nil {
			t.Fatal(err)
		}
		got := state.handle(req)
		if !got.OK || !strings.Contains(got.Result.HTML, `id="`+prefix+`heading"`) ||
			!strings.Contains(got.Result.HTML, `href="#`+prefix+`fn:1"`) {
			t.Fatalf("prefix %q: unexpected response %+v", prefix, got)
		}
		if oneShot := Handle(req); !reflect.DeepEqual(got, oneShot) {
			t.Fatalf("prefix %q: session and one-shot responses differ", prefix)
		}
	}
	if len(state.renderers) != 1 {
		t.Fatalf("id prefixes must share one warm parser, got %d", len(state.renderers))
	}
	if _, ok := state.renderers[Options{}.key()]; !ok {
		t.Fatal("the warm parser must be keyed without the id prefix")
	}
	plain := state.handle(Request{ID: "plain", Op: "render", Source: source})
	if !plain.OK || !strings.Contains(plain.Result.HTML, `id="heading"`) {
		t.Fatalf("a request without id_prefix must not inherit one: %+v", plain)
	}

	responses := serveRequests(t, `{"id":"digit","op":"render","source":"# A","options":{"id_prefix":"1a"}}
{"id":"space","op":"render","source":"# A","options":{"id_prefix":"a b"}}
{"id":"type","op":"render","source":"# A","options":{"id_prefix":1}}
{"id":"ok","op":"render","source":"# A","options":{"id_prefix":"a"}}
`)
	for i, code := range []string{"render_failed", "render_failed", "invalid_json"} {
		if responses[i].Error == nil || responses[i].Error.Code != code {
			t.Fatalf("response %d: expected %s, got %+v", i, code, responses[i])
		}
	}
	if !responses[0].OK && !strings.Contains(responses[0].Error.Message, "id prefix") {
		t.Fatalf("invalid prefix error must name the option: %+v", responses[0].Error)
	}
	if !responses[3].OK || !strings.Contains(responses[3].Result.HTML, `id="aa"`) {
		t.Fatalf("a valid request after errors must render: %+v", responses[3])
	}
}

// TestIDPrefix_SessionKeyIgnoresPrefixOnly checks the warm renderer cache key:
// renders that differ only in id_prefix share one renderer, while renders that
// differ in safe_attrs or video_hosts get their own. The id prefix must still
// reach each render, and parser options must not leak between renderers.
func TestIDPrefix_SessionKeyIgnoresPrefixOnly(t *testing.T) {
	source := "# Intro\n\n![Clip](https://videos.example.com/a.mp4)\n"
	hosts := []string{"videos.example.com"}
	render := func(state *session, id string, options Options) Response {
		t.Helper()
		got := state.handle(Request{ID: id, Op: "render", Source: source, Options: options})
		if !got.OK {
			t.Fatalf("%s: %+v", id, got)
		}
		if oneShot := Handle(Request{ID: id, Op: "render", Source: source, Options: options}); !reflect.DeepEqual(got, oneShot) {
			t.Fatalf("%s: session and one-shot responses differ", id)
		}
		return got
	}

	state := &session{}
	base := Options{SafeAttrs: true, VideoHosts: hosts}
	first, second := base, base
	first.IDPrefix, second.IDPrefix = "note-1-", "note-2-"
	a := render(state, "a", first)
	b := render(state, "b", second)
	if len(state.renderers) != 1 {
		t.Fatalf("renders differing only in id_prefix must share one renderer, got %d", len(state.renderers))
	}
	if first.key() != second.key() || first.key() != base.key() {
		t.Fatal("id_prefix must not be part of the session key")
	}
	if !strings.Contains(a.Result.HTML, `id="note-1-intro"`) || !strings.Contains(b.Result.HTML, `id="note-2-intro"`) ||
		strings.Contains(b.Result.HTML, "note-1-") {
		t.Fatalf("each render must use its own prefix:\n%s\n%s", a.Result.HTML, b.Result.HTML)
	}

	for _, variant := range []struct {
		name    string
		options Options
		video   bool
	}{
		{"without safe_attrs", Options{VideoHosts: hosts, IDPrefix: "note-3-"}, true},
		{"other video_hosts", Options{SafeAttrs: true, VideoHosts: []string{"other.example"}, IDPrefix: "note-4-"}, false},
		{"empty video_hosts", Options{SafeAttrs: true, VideoHosts: []string{}, IDPrefix: "note-5-"}, false},
		{"default video_hosts", Options{SafeAttrs: true, IDPrefix: "note-6-"}, true},
	} {
		before := len(state.renderers)
		if variant.options.key() == base.key() {
			t.Fatalf("%s: must not share the base session key", variant.name)
		}
		got := render(state, variant.name, variant.options)
		if len(state.renderers) != before+1 {
			t.Fatalf("%s: must get its own renderer, have %d after %d", variant.name, len(state.renderers), before)
		}
		if hasVideo := strings.Contains(got.Result.HTML, "<video"); hasVideo != variant.video {
			t.Fatalf("%s: video rendered=%v, want %v:\n%s", variant.name, hasVideo, variant.video, got.Result.HTML)
		}
	}
	if again := render(state, "again", first); again.Result.HTML != a.Result.HTML || len(state.renderers) != 5 {
		t.Fatalf("the shared renderer must be reused unchanged (renderers=%d)", len(state.renderers))
	}
}
