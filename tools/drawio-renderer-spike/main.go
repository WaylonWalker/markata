// Experimental executable; not a Markata renderer or a production trust boundary.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/dop251/goja"
)

//go:embed index.cjs
var bundle string

const maxBytes = 4 << 20

type result struct {
	SVG      string            `json:"svg"`
	Warnings []json.RawMessage `json:"warnings"`
	Width    float64           `json:"width"`
	Height   float64           `json:"height"`
}

func render(ctx context.Context, source string, page int) (result, error) {
	var out result
	if len(source) == 0 || len(source) > maxBytes || page < 0 {
		return out, errors.New("invalid source size or page")
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	model, err := selectPage(source, page)
	if err != nil {
		return out, err
	}
	vm := goja.New()
	stop := context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	defer stop()
	if _, err := vm.RunString("var module = {exports:{}}; var exports = module.exports;"); err != nil {
		return out, fmt.Errorf("initialize CommonJS: %w", err)
	}
	if _, err := vm.RunString(bundle); err != nil {
		return out, fmt.Errorf("load renderer: %w", err)
	}
	if err := vm.Set("diagramSource", model); err != nil {
		return out, err
	}
	value, err := vm.RunString("JSON.stringify(module.exports.render(diagramSource, {page:0,idPrefix:'markata-spike',allowExternalImages:false,limits:{maxLength:4194304},maxPageSize:4194304}))")
	if err != nil {
		return out, fmt.Errorf("render: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	raw := value.String()
	if len(raw) > maxBytes*2 {
		return out, errors.New("renderer result too large")
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return out, fmt.Errorf("decode render result: %w", err)
	}
	if len(out.SVG) == 0 || len(out.SVG) > maxBytes || out.Width <= 0 || out.Height <= 0 {
		return out, errors.New("invalid SVG result")
	}
	if len(out.Warnings) != 0 {
		return out, fmt.Errorf("renderer warnings: %s", out.Warnings)
	}
	return out, nil
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("usage: drawio-spike INPUT.drawio")
	}
	file, err := os.Open(os.Args[1])
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	out, err := render(ctx, string(data), 0)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "rendered %gx%g in %s (%d SVG bytes)\n", out.Width, out.Height, time.Since(start), len(out.SVG))
	_, err = io.WriteString(os.Stdout, out.SVG)
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
