//go:build drawio_experimental && !js

package visualizations

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dop251/goja"
)

//go:embed drawio_bundle/index.cjs
var drawioBundle string

const drawioMaxBytes = 4 << 20

type drawioResult struct {
	SVG      string            `json:"svg"`
	Warnings []json.RawMessage `json:"warnings"`
	Width    float64           `json:"width"`
	Height   float64           `json:"height"`
}

func renderDrawio(ctx context.Context, source string, page int) (drawioResult, error) {
	var out drawioResult
	if len(source) == 0 || len(source) > drawioMaxBytes || page < 0 {
		return out, errors.New("invalid source size or page")
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	model, err := selectDrawioPage(source, page)
	if err != nil {
		return out, err
	}
	vm := goja.New()
	stop := context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	defer stop()
	if _, err := vm.RunString("var module = {exports:{}}; var exports = module.exports;"); err != nil {
		return out, fmt.Errorf("initialize CommonJS: %w", err)
	}
	if _, err := vm.RunString(drawioBundle); err != nil {
		return out, fmt.Errorf("load renderer: %w", err)
	}
	if err := vm.Set("diagramSource", model); err != nil {
		return out, err
	}
	value, err := vm.RunString("JSON.stringify(module.exports.render(diagramSource, {page:0,idPrefix:'markata-drawio',allowExternalImages:false,limits:{maxLength:4194304,maxElements:10000,maxDepth:64},maxPageSize:4194304}))")
	if err != nil {
		return out, fmt.Errorf("render: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	raw := value.String()
	if len(raw) > drawioMaxBytes*2 {
		return out, errors.New("renderer result too large")
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return out, fmt.Errorf("decode render result: %w", err)
	}
	if len(out.SVG) == 0 || len(out.SVG) > drawioMaxBytes || out.Width <= 0 || out.Height <= 0 || out.Width > 8192 || out.Height > 8192 || out.Width*out.Height > 16000000 {
		return out, errors.New("invalid SVG result")
	}
	if len(out.Warnings) != 0 {
		return out, fmt.Errorf("renderer warnings: %s", out.Warnings)
	}
	return out, nil
}

// DrawioRenderer is experimental; it is not enabled in release builds.
type DrawioRenderer struct{}

func (DrawioRenderer) ID() string { return "drawio" }

func (DrawioRenderer) Version() string {
	return fmt.Sprintf("experimental-0.1.0-v1:%x", sha256.Sum256([]byte(drawioBundle)))
}

var drawioSlots = make(chan struct{}, 2)

func (DrawioRenderer) RenderSVG(ctx context.Context, req Request) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	select {
	case drawioSlots <- struct{}{}:
		defer func() { <-drawioSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	out, err := renderDrawio(ctx, req.Source, 0)
	if err != nil {
		return nil, err
	}
	data := []byte(out.SVG)
	if _, err := NewSVGAsset(data); err != nil {
		return nil, err
	}
	return data, nil
}
