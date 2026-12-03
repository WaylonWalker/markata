//go:build drawio_experimental && !js

package visualizations

import (
	"context"
	"strings"
	"testing"
)

func TestDrawioExperimentalRejectsUnsafeSources(t *testing.T) {
	const head = "<mxGraphModel><root><mxCell id=\"0\"/>"
	const tail = "</root></mxGraphModel>"
	for _, source := range []string{
		"<!DOCTYPE mxGraphModel>" + head + tail,
		head + tail + "<mxGraphModel/>",
		head + "<mxCell id=\"a\" parent=\"b\"/><mxCell id=\"b\" parent=\"a\"/>" + tail,
		head + "<mxCell id=\"0\"/>" + tail,
		head + "<mxCell id=\"a\" parent=\"missing\"/>" + tail,
		head + "<object id=\"a\" link=\"https://example.org\"><mxCell parent=\"0\"/></object>" + tail,
		head + "<mxCell id=\"a\" parent=\"0\" style=\"shape=image;image=https://example.org\"/>" + tail,
		head + strings.Repeat("<mxCell id=\"a\"/>", 1025) + tail,
	} {
		if _, err := (DrawioRenderer{}).RenderSVG(context.Background(), Request{Source: source}); err == nil {
			t.Fatalf("unsafe diagram accepted: %.120s", source)
		}
	}
}

func TestDrawioExperimentalBundleChecksum(t *testing.T) {
	const want = "experimental-0.1.0-v1:13d33c42c64a0cb7188702438f2fe3d14eaaf6a52aadfd8474c39297adeb31a4"
	if got := (DrawioRenderer{}).Version(); got != want {
		t.Fatalf("unexpected embedded bundle: %s", got)
	}
}
