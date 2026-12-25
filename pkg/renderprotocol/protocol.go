// Package renderprotocol exposes a transport-neutral request/response envelope
// for the standalone Go renderer. The stdio adapter uses newline-delimited JSON.
package renderprotocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/plugins"
)

const (
	// MaxFrameBytes bounds one newline-delimited request, including JSON framing.
	MaxFrameBytes = 1 << 20
	// MaxSourceBytes matches the local editor's limit for individual documents.
	MaxSourceBytes    = 200_000
	MaxRequestIDBytes = 128
)

// Options uses JSON field names independent of Go struct-field matching.
type Options struct {
	Unsafe         bool   `json:"unsafe,omitempty"`
	InlineAssets   bool   `json:"inline_assets,omitempty"`
	AssetBase      string `json:"asset_base,omitempty"`
	MermaidMode    string `json:"mermaid_mode,omitempty"`
	KubernetesLabs string `json:"kubernetes_labs,omitempty"`
	ChartTable     string `json:"chart_table,omitempty"`
	SafeAttrs      bool   `json:"safe_attrs,omitempty"`
	SafeIDPrefix   string `json:"safe_id_prefix,omitempty"`
	// SafeDataAttrs extends the data-* names authors may write.
	SafeDataAttrs []string `json:"safe_data_attrs,omitempty"`
	// VideoHosts restricts video hosts when present; [] allows none.
	VideoHosts []string `json:"video_hosts,omitempty"`
	// IDPrefix namespaces one document's generated ids. It is applied per
	// request and is not part of the warm parser cache key (see key).
	IDPrefix string `json:"id_prefix,omitempty"`
}

// standalone maps request options onto renderer options.
func (o Options) standalone(config *models.Config) plugins.StandaloneOptions {
	return plugins.StandaloneOptions{
		Config: config, Unsafe: o.Unsafe, InlineAssets: o.InlineAssets,
		AssetBase: o.AssetBase, MermaidMode: o.MermaidMode,
		KubernetesLabs: o.KubernetesLabs, ChartTable: o.ChartTable,
		SafeAttrs: o.SafeAttrs, VideoHosts: o.VideoHosts,
		SafeDataAttrs: o.SafeDataAttrs, SafeIDPrefix: o.SafeIDPrefix,
		IDPrefix: o.IDPrefix,
	}
}

// key identifies renderers with identical parser options. Options holds
// slices, so it cannot be a map key itself. Every string is quoted and each
// list is encoded entry by entry (keyList), so no two distinct option sets
// share a key, and nil and empty VideoHosts stay distinct. IDPrefix is left
// out: it is applied per render (RenderWithIDPrefix), so documents with
// different prefixes share a warm renderer.
func (o Options) key() string {
	return fmt.Sprintf("%t %t %q %q %q %q %t %s %s %q", o.Unsafe, o.InlineAssets, o.AssetBase,
		o.MermaidMode, o.KubernetesLabs, o.ChartTable, o.SafeAttrs, keyList(o.VideoHosts),
		keyList(o.SafeDataAttrs), o.SafeIDPrefix)
}

// keyList encodes a list for key: "nil", or each entry quoted inside [ ].
func keyList(values []string) string {
	if values == nil {
		return "nil"
	}
	var b strings.Builder
	b.WriteByte('[')
	for _, value := range values {
		b.WriteString(strconv.Quote(value))
		b.WriteByte(' ')
	}
	b.WriteByte(']')
	return b.String()
}

// Request is the v1 request envelope shared by future protocol adapters.
type Request struct {
	ID      string  `json:"id"`
	Op      string  `json:"op"`
	Source  string  `json:"source,omitempty"`
	Options Options `json:"options,omitempty"`
	// Features names the standalone features of an "assets" request.
	Features []string `json:"features,omitempty"`
}

// ProtocolError is a stable machine-readable error for a single request.
type ProtocolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Response is exactly one response to one nonempty input line.
type Response struct {
	ID           string                          `json:"id,omitempty"`
	OK           bool                            `json:"ok"`
	Result       *plugins.StandaloneResult       `json:"result,omitempty"`
	Capabilities *plugins.StandaloneCapabilities `json:"capabilities,omitempty"`
	Error        *ProtocolError                  `json:"error,omitempty"`
}

func failure(id, code, message string) Response {
	return Response{ID: id, OK: false, Error: &ProtocolError{Code: code, Message: message}}
}

// Handle is transport-neutral. It does not retain per-request configuration.
func Handle(req Request) Response {
	return handleWithConfig(req, nil)
}

func handleWithConfig(req Request, config *models.Config) Response {
	if req.ID == "" || len(req.ID) > MaxRequestIDBytes {
		return failure("", "invalid_id", "id must contain 1 to 128 UTF-8 bytes")
	}
	if req.Features != nil && req.Op != "assets" {
		return failure(req.ID, "invalid_request", "features is valid only for the assets operation")
	}
	switch req.Op {
	case "capabilities":
		caps := plugins.GetStandaloneCapabilities()
		return Response{ID: req.ID, OK: true, Capabilities: &caps}
	case "render":
		if len(req.Source) > MaxSourceBytes {
			return failure(req.ID, "source_too_large", fmt.Sprintf("source exceeds %d bytes", MaxSourceBytes))
		}
		result, err := plugins.RenderStandalone(req.Source, req.Options.standalone(config))
		if err != nil {
			return failure(req.ID, "render_failed", err.Error())
		}
		return Response{ID: req.ID, OK: true, Result: result}
	case "assets":
		result, err := plugins.StandaloneAssets(req.Features, req.Options.standalone(config))
		if errors.Is(err, plugins.ErrUnknownStandaloneFeature) {
			return failure(req.ID, "unknown_feature", err.Error())
		}
		if err != nil {
			return failure(req.ID, "render_failed", err.Error())
		}
		return Response{ID: req.ID, OK: true, Result: result}
	case "shutdown":
		return Response{ID: req.ID, OK: true}
	default:
		return failure(req.ID, "unsupported_operation", fmt.Sprintf("unsupported operation %q", req.Op))
	}
}

// session keeps configured parsers warm within one sequential stdio connection.
// An individual StandaloneRenderer must never be shared across concurrent calls.
type session struct {
	renderers map[string]*plugins.StandaloneRenderer
	base      plugins.StandaloneOptions
}

func (s *session) handle(req Request) Response {
	if req.Op != "render" || req.ID == "" || len(req.ID) > MaxRequestIDBytes ||
		len(req.Source) > MaxSourceBytes || req.Features != nil {
		return handleWithConfig(req, s.base.Config)
	}
	if s.renderers == nil {
		s.renderers = make(map[string]*plugins.StandaloneRenderer)
	}
	key := req.Options.key()
	renderer := s.renderers[key]
	if renderer == nil {
		// Limit variants when clients provide arbitrary asset base URLs.
		if len(s.renderers) >= 8 {
			s.renderers = make(map[string]*plugins.StandaloneRenderer)
		}
		// The cached renderer carries no prefix; each render passes its own.
		shared := req.Options
		shared.IDPrefix = ""
		renderer = plugins.NewStandaloneRenderer(shared.standalone(s.base.Config))
		s.renderers[key] = renderer
	}
	result, err := renderer.RenderWithIDPrefix(req.Source, req.Options.IDPrefix)
	if err != nil {
		return failure(req.ID, "render_failed", err.Error())
	}
	return Response{ID: req.ID, OK: true, Result: result}
}

// DecodeRequest rejects unexpected fields and multiple JSON values in a line.
func DecodeRequest(line []byte) (Request, error) {
	var req Request
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return Request{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return Request{}, errors.New("multiple JSON values in one request")
		}
		return Request{}, err
	}
	return req, nil
}

// Serve processes many requests with one running Go renderer. It emits only
// JSON response lines to out. A malformed request is isolated from later lines.
// An oversized frame is consumed without buffering it fully in memory.
func Serve(in io.Reader, out io.Writer) error {
	return ServeWithOptions(in, out, plugins.StandaloneOptions{})
}

// ServeWithOptions pins the host's site configuration to this warm process.
// Request-level asset and safety options remain isolated per document.
func ServeWithOptions(in io.Reader, out io.Writer, options plugins.StandaloneOptions) error {
	reader := bufio.NewReaderSize(in, 64*1024)
	encoder := json.NewEncoder(out)
	state := &session{base: options}
	for {
		line, oversized, err := readFrame(reader)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read stdio request: %w", err)
		}
		if oversized {
			if err := encoder.Encode(failure("", "frame_too_large",
				fmt.Sprintf("request exceeds %d bytes", MaxFrameBytes))); err != nil {
				return err
			}
			continue
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		req, err := DecodeRequest(line)
		if err != nil {
			if err := encoder.Encode(failure("", "invalid_json", err.Error())); err != nil {
				return err
			}
			continue
		}
		resp := state.handle(req)
		if err := encoder.Encode(resp); err != nil {
			return err
		}
		if req.Op == "shutdown" && resp.OK {
			return nil
		}
	}
}

// readFrame retains at most MaxFrameBytes while draining any oversized input
// through its newline, so one bad frame does not desynchronize the stream.
func readFrame(reader *bufio.Reader) (data []byte, tooLarge bool, readErr error) {
	var line []byte
	oversized := false
	for {
		part, err := reader.ReadSlice('\n')
		if !oversized && len(line)+len(part) > MaxFrameBytes {
			oversized = true
			line = nil
		}
		if !oversized {
			line = append(line, part...)
		}
		switch {
		case err == nil:
			return bytes.TrimSuffix(line, []byte{'\n'}), oversized, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if !oversized && len(line) == 0 {
				return nil, false, io.EOF
			}
			return line, oversized, nil
		default:
			return nil, false, err
		}
	}
}
