package main

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/base64"
	"encoding/xml"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func renderFixture(t *testing.T, source string, page int) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := render(ctx, source, page)
	if err != nil {
		t.Fatal(err)
	}
	var root struct{ XMLName xml.Name }
	if err := xml.Unmarshal([]byte(out.SVG), &root); err != nil || root.XMLName.Local != "svg" {
		t.Fatalf("invalid SVG root: %v %v", root.XMLName, err)
	}
	return out
}

func TestBrowserless(t *testing.T) {
	source, err := os.ReadFile("flow.drawio")
	if err != nil {
		t.Fatal(err)
	}
	first := renderFixture(t, string(source), 0)
	if !strings.Contains(first.SVG, "Start") || !strings.Contains(first.SVG, "Finish") {
		t.Fatal("missing labels")
	}
	if first.SVG != renderFixture(t, string(source), 0).SVG {
		t.Fatal("nondeterministic output")
	}

	var compressed bytes.Buffer
	w, err := flate.NewWriter(&compressed, flate.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(url.PathEscape(string(source)))); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	packed := "<mxfile><diagram id=\"first\" name=\"Page 1\">" + base64.StdEncoding.EncodeToString(compressed.Bytes()) + "</diagram></mxfile>"
	out := renderFixture(t, packed, 0)
	if !strings.Contains(out.SVG, "Start") || !strings.Contains(out.SVG, "Finish") {
		t.Fatal("compressed page missing labels")
	}
	multi := "<mxfile><diagram id=\"a\" name=\"First\">" + string(source) + "</diagram><diagram id=\"b\" name=\"Second\">" + strings.ReplaceAll(string(source), "Finish", "Second page") + "</diagram></mxfile>"
	out = renderFixture(t, multi, 1)
	if !strings.Contains(out.SVG, "Second page") || strings.Contains(out.SVG, "Finish") {
		t.Fatal("incorrect page selection")
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := render(ctx, "<mxGraphModel/>", 0); err == nil {
		t.Fatal("expected cancellation")
	}
}

func BenchmarkRender(b *testing.B) {
	source, err := os.ReadFile("flow.drawio")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, err := render(ctx, string(source), 0)
		cancel()
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestSelectPageLimits(t *testing.T) {
	var compressed bytes.Buffer
	w, err := flate.NewWriter(&compressed, flate.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(bytes.Repeat([]byte("a"), maxBytes+1)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	packed := "<mxfile><diagram>" + base64.StdEncoding.EncodeToString(compressed.Bytes()) + "</diagram></mxfile>"
	for _, tc := range []struct {
		source string
		page   int
	}{
		{packed, 0},
		{"<mxfile><diagram>broken!</diagram></mxfile>", 0},
		{"<mxGraphModel/>", 1},
		{"<mxfile/>", 0},
	} {
		if _, err := selectPage(tc.source, tc.page); err == nil {
			t.Fatalf("expected error for page %d", tc.page)
		}
	}
}
