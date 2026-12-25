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
