package renderprotocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

func serveRequests(t *testing.T, input string) []Response {
	t.Helper()
	var output bytes.Buffer
	if err := Serve(strings.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}

	responses := make([]Response, 0, strings.Count(input, "\n")+1)
	for _, line := range strings.Split(strings.TrimSpace(output.String()), "\n") {
		if line == "" {
			continue
		}
		var response Response
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatalf("non-JSON protocol output %q: %v", line, err)
		}
		responses = append(responses, response)
	}
	return responses
}

func TestKubernetesLabs_OptionsAndCache(t *testing.T) {
	source := "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n\n```k8s-view\ncluster: demo\n```\n"
	state := &session{}
	for _, mode := range []string{"off", "static", "interactive", "off", "static", "interactive"} {
		line, err := json.Marshal(map[string]any{"id": mode, "op": "render", "source": source,
			"options": map[string]string{"kubernetes_labs": mode}})
		if err != nil {
			t.Fatal(err)
		}
		req, err := DecodeRequest(line)
		if err != nil {
			t.Fatal(err)
		}
		got := state.handle(req)
		oneShot := Handle(req)
		if !got.OK || !reflect.DeepEqual(got, oneShot) ||
			got.Result.Features["kubernetes_labs"] != (mode != "off") {
			t.Fatalf("mode %s: unexpected response %+v", mode, got)
		}
	}
	if len(state.renderers) != 3 {
		t.Fatalf("wanted three mode variants, got %d", len(state.renderers))
	}
	for i := 0; i < 10; i++ {
		state.handle(Request{ID: "bounded", Op: "render", Source: source,
			Options: Options{AssetBase: fmt.Sprintf("/%d", i)}})
		if len(state.renderers) > 8 {
			t.Fatal("cache exceeded eight variants")
		}
	}
	responses := serveRequests(t, `{"id":"invalid","op":"render","options":{"kubernetes_labs":"bad"}}
	{"id":"unknown","op":"render","options":{"kubernetes_lab":"off"}}
	{"id":"wrong-type","op":"render","options":{"kubernetes_labs":true}}
	`)
	for i, code := range []string{"render_failed", "invalid_json", "invalid_json"} {
		if responses[i].Error == nil || responses[i].Error.Code != code {
			t.Fatalf("response %d: expected %s, got %+v", i, code, responses[i])
		}
	}
	caps := Handle(Request{ID: "caps", Op: "capabilities"}).Capabilities
	expectedCaps := plugins.GetStandaloneCapabilities()
	if !reflect.DeepEqual(caps, &expectedCaps) ||
		!reflect.DeepEqual(caps.KubernetesLabsModes, []string{"off", "static", "interactive"}) {
		t.Fatalf("capabilities mismatch: %+v", caps)
	}
}
func TestServe_MultipleRequestsAndCapabilities(t *testing.T) {
	input := `{"id":"a","op":"render","source":"# Hello"}
{"id":"b","op":"capabilities"}
{"id":"c","op":"render","source":"## Again","options":{"inline_assets":true}}
`
	responses := serveRequests(t, input)
	if len(responses) != 3 {
		t.Fatalf("expected three responses, got %d", len(responses))
	}
	if !responses[0].OK || responses[0].ID != "a" || !strings.Contains(responses[0].Result.HTML, "Hello") {
		t.Fatalf("bad first render: %+v", responses[0])
	}
	if !responses[1].OK || responses[1].Capabilities == nil ||
		responses[1].Capabilities.SchemaVersion != plugins.StandaloneSchemaVersion {
		t.Fatalf("missing capabilities: %+v", responses[1])
	}
	if !responses[2].OK || responses[2].ID != "c" || !strings.Contains(responses[2].Result.HeadHTML, "<style>") {
		t.Fatalf("bad inline render: %+v", responses[2])
	}
}

func TestServe_OneShotEquivalence(t *testing.T) {
	source := "# Exact output\n\n- one\n- two"
	oneShot, err := plugins.RenderStandalone(source, plugins.StandaloneOptions{InlineAssets: false})
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(Request{ID: "same", Op: "render", Source: source})
	if err != nil {
		t.Fatal(err)
	}
	responses := serveRequests(t, string(request)+"\n")
	if len(responses) != 1 || !responses[0].OK {
		t.Fatalf("expected successful response: %+v", responses)
	}
	if !reflect.DeepEqual(oneShot, responses[0].Result) {
		t.Fatal("stdio and one-shot renderer diverged")
	}
}

func TestServe_ErrorsDoNotKillStream(t *testing.T) {
	input := `{"id":"bad","op":"render","optionz":{}}
not json
{"id":"unknown","op":"frobnicate"}
{"id":"big","op":"render","source":"` + strings.Repeat("x", MaxSourceBytes+1) + `"}
{"id":"good","op":"render","source":"OK"}
`
	responses := serveRequests(t, input)
	if len(responses) != 5 {
		t.Fatalf("expected five responses, got %d", len(responses))
	}
	for i, code := range []string{"invalid_json", "invalid_json", "unsupported_operation", "source_too_large"} {
		if responses[i].OK || responses[i].Error == nil || responses[i].Error.Code != code {
			t.Fatalf("response %d: wanted %s, got %+v", i, code, responses[i])
		}
	}
	if !responses[4].OK || responses[4].ID != "good" {
		t.Fatalf("invalid line prevented next render: %+v", responses[4])
	}
}

func TestServe_OversizedFrameDrainsUntilNewline(t *testing.T) {
	input := strings.Repeat("x", MaxFrameBytes+1) + "\n" + `{"id":"after","op":"capabilities"}` + "\n"
	responses := serveRequests(t, input)
	if len(responses) != 2 || responses[0].Error == nil ||
		responses[0].Error.Code != "frame_too_large" || !responses[1].OK {
		t.Fatalf("frame boundary lost: %+v", responses)
	}
}

func TestServe_ShutdownStopsAtBoundary(t *testing.T) {
	responses := serveRequests(t, `{"id":"quit","op":"shutdown"}
{"id":"never","op":"render","source":"NOT REACHED"}
`)
	if len(responses) != 1 || !responses[0].OK || responses[0].ID != "quit" {
		t.Fatalf("shutdown did not terminate cleanly: %+v", responses)
	}
}

func TestDecodeRequest_RejectsExtraJSON(t *testing.T) {
	if _, err := DecodeRequest([]byte(`{"id":"a","op":"capabilities"} true`)); err == nil {
		t.Fatal("multiple JSON values accepted")
	}
	if _, err := DecodeRequest([]byte(`{"id":"a","op":"render","options":{"unknown":true}}`)); err == nil {
		t.Fatal("unknown nested option accepted")
	}
}

func TestHandle_RequiresID(t *testing.T) {
	r := Handle(Request{Op: "capabilities"})
	if r.OK || r.Error == nil || r.Error.Code != "invalid_id" {
		t.Fatalf("missing ID incorrectly accepted: %+v", r)
	}
}
func TestSessionCachesParserByOptions(t *testing.T) {
	s := &session{}
	first := s.handle(Request{ID: "1", Op: "render", Source: "# First"})
	second := s.handle(Request{ID: "2", Op: "render", Source: "# Second"})
	if !first.OK || !second.OK || !strings.Contains(second.Result.HTML, "Second") {
		t.Fatalf("cannot reuse parser: first=%+v second=%+v", first, second)
	}
	normal := Options{}
	cached := s.renderers[normal.key()]
	if cached == nil || len(s.renderers) != 1 {
		t.Fatalf("missing reusable parser: %+v", s.renderers)
	}
	withHTML := s.handle(Request{ID: "3", Op: "render",
		Source: "<b>trusted</b>", Options: Options{Unsafe: true}})
	if !withHTML.OK || !strings.Contains(withHTML.Result.HTML, "<b>trusted</b>") {
		t.Fatalf("unsafe option lost: %+v", withHTML)
	}
	if s.renderers[normal.key()] != cached || len(s.renderers) != 2 {
		t.Fatal("options shared state or original parser discarded")
	}
	for i := 0; i < 9; i++ {
		response := s.handle(Request{ID: "variant", Op: "render", Source: "plain",
			Options: Options{AssetBase: fmt.Sprintf("/assets-%d", i)}})
		if !response.OK {
			t.Fatalf("variant %d: %+v", i, response)
		}
	}
	if len(s.renderers) > 8 {
		t.Fatalf("unbounded parser cache: %d", len(s.renderers))
	}
}

func TestServe_NativeMermaidMode(t *testing.T) {
	source := "```mermaid\nflowchart LR\n A[Load] --> B[Serve]\n```"
	request, err := json.Marshal(Request{ID: "native", Op: "render", Source: source,
		Options: Options{MermaidMode: "go"}})
	if err != nil {
		t.Fatal(err)
	}
	responses := serveRequests(t, string(request)+"\n")
	if len(responses) != 1 || !responses[0].OK || responses[0].Result == nil {
		t.Fatalf("native protocol render failed: %+v", responses)
	}
	if !strings.Contains(responses[0].Result.HTML, "<svg") {
		t.Fatal("native response missing SVG")
	}
	for _, asset := range responses[0].Result.Assets {
		if strings.Contains(asset.ID, "mermaid.min.js") {
			t.Fatal("native response shipped Mermaid browser runtime")
		}
	}
}

func TestSafeAttrsAndVideoHosts_OptionsAndCache(t *testing.T) {
	source := "::: md-box {onclick=\"x\" style=\"color:red\" data-tone=\"info\"}\n![Clip](https://videos.example.com/a.mp4)\n\n![Other](https://evil.example/b.mp4)\n:::\n"
	state := &session{}
	requests := []string{
		`{"id":"safe","op":"render","source":` + mustJSON(t, source) + `,"options":{"safe_attrs":true,"video_hosts":["videos.example.com"]}}`,
		`{"id":"none","op":"render","source":` + mustJSON(t, source) + `,"options":{"safe_attrs":true,"video_hosts":[]}}`,
		`{"id":"default","op":"render","source":` + mustJSON(t, source) + `}`,
	}
	results := make([]Response, 0, len(requests))
	for _, line := range requests {
		req, err := DecodeRequest([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		got := state.handle(req)
		if !got.OK || !reflect.DeepEqual(got, Handle(req)) {
			t.Fatalf("%s: session and one-shot responses differ: %+v", req.ID, got)
		}
		results = append(results, got)
	}
	safe, none, normal := results[0].Result.HTML, results[1].Result.HTML, results[2].Result.HTML
	if strings.Contains(safe, "color:red") || strings.Contains(safe, "onclick") || !strings.Contains(safe, `data-tone="info"`) ||
		!strings.Contains(safe, `<source src="https://videos.example.com/a.mp4"`) ||
		!strings.Contains(safe, `<a class="md-video-link" href="https://evil.example/b.mp4">Other</a>`) {
		t.Fatalf("safe_attrs/video_hosts not applied:\n%s", safe)
	}
	if strings.Contains(none, "<video") {
		t.Fatalf("empty video_hosts allowed a video:\n%s", none)
	}
	if strings.Contains(normal, "md-video-link") {
		t.Fatalf("default options changed video output:\n%s", normal)
	}
	if len(state.renderers) != 3 {
		t.Fatalf("nil and empty video_hosts must use separate renderers, got %d", len(state.renderers))
	}
	responses := serveRequests(t, `{"id":"both","op":"render","source":"x","options":{"safe_attrs":true,"unsafe":true}}
{"id":"host","op":"render","source":"x","options":{"video_hosts":["https://videos.example.com/"]}}
{"id":"type","op":"render","source":"x","options":{"video_hosts":"videos.example.com"}}
{"id":"data","op":"render","source":"x","options":{"safe_data_attrs":["data-markata-x"]}}
{"id":"prefix","op":"render","source":"x","options":{"safe_id_prefix":"u-"}}
`)
	for i, code := range []string{"render_failed", "render_failed", "invalid_json", "render_failed", "render_failed"} {
		if responses[i].Error == nil || responses[i].Error.Code != code {
			t.Fatalf("response %d: expected %s, got %+v", i, code, responses[i])
		}
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSafeDataAttrsAndIDPrefix_Options(t *testing.T) {
	source := "# Intro\n\n::: md-box {data-step-color=\"red\" data-hx-get=\"/x\"}\nx\n:::\n"
	state := &session{}
	line := `{"id":"1","op":"render","source":` + mustJSON(t, source) + `,"options":{"safe_attrs":true,"safe_data_attrs":["data-step-color"],"safe_id_prefix":"user-content-"}}`
	req, err := DecodeRequest([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	got := state.handle(req)
	if !got.OK || !reflect.DeepEqual(got, Handle(req)) {
		t.Fatalf("unexpected response %+v", got)
	}
	html := got.Result.HTML
	if !strings.Contains(html, `<h1 id="user-content-intro">`) || !strings.Contains(html, `data-step-color="red"`) || strings.Contains(html, "data-hx-get") {
		t.Fatalf("options not applied:\n%s", html)
	}
	plain := state.handle(Request{ID: "2", Op: "render", Source: source, Options: Options{SafeAttrs: true}})
	if strings.Contains(plain.Result.HTML, "data-step-color") || len(state.renderers) != 2 {
		t.Fatalf("options leaked between cached renderers (%d):\n%s", len(state.renderers), plain.Result.HTML)
	}
}

func TestServe_AssetsOperation(t *testing.T) {
	responses := serveRequests(t, `{"id":"a","op":"assets","features":["chartjs","mermaid"],"options":{"mermaid_mode":"client","asset_base":"/md"}}
{"id":"b","op":"assets","features":["sparkles"]}
{"id":"c","op":"render","source":"# Hi","features":["chartjs"]}
{"id":"d","op":"assets","options":{"chart_table":"bogus"}}
{"id":"e","op":"render","source":"# Still alive"}
`)
	if len(responses) != 5 {
		t.Fatalf("expected five responses, got %+v", responses)
	}
	want, err := plugins.StandaloneAssets([]string{"chartjs", "mermaid"},
		plugins.StandaloneOptions{MermaidMode: "client", AssetBase: "/md"})
	if err != nil {
		t.Fatal(err)
	}
	if !responses[0].OK || responses[0].ID != "a" || !reflect.DeepEqual(responses[0].Result.Assets, want.Assets) ||
		responses[0].Result.BodyEndHTML != want.BodyEndHTML || responses[0].Result.HTML != "" {
		t.Fatalf("assets response differs from StandaloneAssets: %+v", responses[0])
	}
	for i, code := range map[int]string{1: "unknown_feature", 2: "invalid_request", 3: "render_failed"} {
		if responses[i].OK || responses[i].Error == nil || responses[i].Error.Code != code {
			t.Fatalf("response %d: expected %s, got %+v", i, code, responses[i])
		}
	}
	if !strings.Contains(responses[1].Error.Message, "valid features: ") || !strings.Contains(responses[1].Error.Message, "tabs") {
		t.Fatalf("unknown feature error must list valid names: %s", responses[1].Error.Message)
	}
	if !responses[4].OK {
		t.Fatalf("errors must not kill the stream: %+v", responses[4])
	}
}

func TestServe_ChartTableOption(t *testing.T) {
	chart := "```chartjs\n{\"type\":\"bar\",\"data\":{\"labels\":[\"A\"],\"datasets\":[{\"data\":[1]}]}}\n```\n"
	state := &session{}
	for _, tt := range []struct{ mode, want string }{
		{"", `<details class="chartjs-data" open>`},
		{"auto", `<details class="chartjs-data" open>`},
		{"open", `<details class="chartjs-data" open>`},
		{"closed", `<details class="chartjs-data">`},
	} {
		req := Request{ID: "chart-" + tt.mode, Op: "render", Source: chart, Options: Options{ChartTable: tt.mode}}
		got := state.handle(req)
		if !got.OK || !strings.Contains(got.Result.HTML, tt.want) {
			t.Fatalf("chart_table %q: expected %s, got %+v", tt.mode, tt.want, got)
		}
		if !reflect.DeepEqual(got, Handle(req)) {
			t.Fatalf("chart_table %q: session and one-shot responses differ", tt.mode)
		}
	}
	bad := state.handle(Request{ID: "bad", Op: "render", Source: chart, Options: Options{ChartTable: "collapsed"}})
	if bad.OK || bad.Error.Code != "render_failed" {
		t.Fatalf("invalid chart_table must fail the request: %+v", bad)
	}
}

// TestOptionsKey_ListsAreUnambiguous checks that list options cannot collide
// in the session key: a session must never reuse a renderer built from other
// (valid) options for a request that a one-shot render rejects.
func TestOptionsKey_ListsAreUnambiguous(t *testing.T) {
	for _, pair := range [][2]Options{
		{{VideoHosts: []string{"a", "b"}}, {VideoHosts: []string{"a\x00b"}}},
		{{VideoHosts: []string{"a"}}, {VideoHosts: []string{"a\x00"}}},
		{{VideoHosts: nil}, {VideoHosts: []string{}}},
		{{SafeDataAttrs: []string{"data-x", "data-y"}}, {SafeDataAttrs: []string{"data-x,data-y"}}},
		{{SafeDataAttrs: []string{"data-x"}, SafeIDPrefix: "u"}, {SafeDataAttrs: []string{"data-x\" \"u"}}},
		{{AssetBase: "a", MermaidMode: "b"}, {AssetBase: "a\x00b"}},
	} {
		if pair[0].key() == pair[1].key() {
			t.Errorf("options %+v and %+v share key %q", pair[0], pair[1], pair[0].key())
		}
	}

	for _, tc := range []struct{ valid, colliding Options }{
		{Options{VideoHosts: []string{"videos.example.com", "other.example"}},
			Options{VideoHosts: []string{"videos.example.com\x00other.example"}}},
		{Options{SafeDataAttrs: []string{"data-x", "data-y"}},
			Options{SafeDataAttrs: []string{"data-x,data-y"}}},
	} {
		state := &session{}
		if got := state.handle(Request{ID: "valid", Op: "render", Source: "x", Options: tc.valid}); !got.OK {
			t.Fatalf("valid options %+v: %+v", tc.valid, got)
		}
		req := Request{ID: "colliding", Op: "render", Source: "x", Options: tc.colliding}
		got, oneShot := state.handle(req), Handle(req)
		if oneShot.OK || got.OK || !reflect.DeepEqual(got, oneShot) {
			t.Fatalf("options %+v must fail in a session as in a one-shot render: session=%+v one-shot=%+v", tc.colliding, got, oneShot)
		}
	}
}
