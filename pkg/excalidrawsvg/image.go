package excalidrawsvg

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
)

// allowedImageTypes lists the raster formats an embedded image may use. SVG
// is deliberately absent: a nested SVG document could carry active content.
var allowedImageTypes = map[string][]byte{
	"image/png":  {0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'},
	"image/jpeg": {0xff, 0xd8, 0xff},
	"image/gif":  []byte("GIF8"),
	mimeWebP:     []byte("RIFF"),
}

// AllowedImageMIMETypes reports whether mime may be embedded as an inline
// raster image. The shared SVG validator uses the same list.
func AllowedImageMIMETypes() []string {
	return []string{"image/png", "image/jpeg", "image/gif", mimeWebP}
}

// sanitizedImageDataURL validates an Excalidraw file and returns a canonical
// base64 data URL. The payload must decode, fit the size limit, and start
// with the signature of its declared type.
func sanitizedImageDataURL(file rawFile) (string, error) {
	header, payload, ok := strings.Cut(file.DataURL, ",")
	if !ok || !strings.HasPrefix(header, "data:") || !strings.HasSuffix(header, ";base64") {
		return "", fmt.Errorf("image is not a base64 data URL")
	}
	mime := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64"))
	signature, allowed := allowedImageTypes[mime]
	if !allowed {
		return "", fmt.Errorf("image type %q is not an allowed raster type", truncateForDiagnostic(mime))
	}
	if file.MimeType != "" && !strings.EqualFold(file.MimeType, mime) {
		return "", fmt.Errorf("image mimeType %q does not match its data URL", truncateForDiagnostic(file.MimeType))
	}
	if base64.StdEncoding.DecodedLen(len(payload)) > maxImageBytes+3 {
		return "", fmt.Errorf("image exceeds the %d-byte limit", maxImageBytes)
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(payload)
		if err != nil {
			return "", fmt.Errorf("image data is not valid base64")
		}
	}
	if len(decoded) > maxImageBytes {
		return "", fmt.Errorf("image exceeds the %d-byte limit", maxImageBytes)
	}
	if !bytes.HasPrefix(decoded, signature) || (mime == mimeWebP && (len(decoded) < 12 || string(decoded[8:12]) != "WEBP")) {
		return "", fmt.Errorf("image data does not match type %s", mime)
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(decoded), nil
}

func uncroppedSize(el *element) (width, height float64) {
	if el.crop != nil {
		return el.width / (el.crop.Width / el.crop.NaturalWidth), el.height / (el.crop.Height / el.crop.NaturalHeight)
	}
	return el.width, el.height
}

func (r *renderer) renderImage(el *element, offX, offY, cx, cy, degree, opacity float64) error {
	file, ok := r.files[el.fileID]
	if el.fileID == "" || !ok {
		r.diagnostics = append(r.diagnostics, fmt.Sprintf("image element %s has no embedded file; it is omitted", el.id))
		return nil
	}
	dataURL, err := sanitizedImageDataURL(file)
	if err != nil {
		return fmt.Errorf("image element %s: %w", el.id, err)
	}
	width := jsRound(el.width)
	height := jsRound(el.height)
	symbolID := "image-" + safeID("file:"+el.fileID)
	uncroppedWidth, uncroppedHeight := el.width, el.height
	if el.crop != nil {
		uncroppedWidth, uncroppedHeight = uncroppedSize(el)
		symbolID = "image-crop-" + safeID(fmt.Sprintf("file:%s:%sx%s", el.fileID, jsNumber(uncroppedWidth), jsNumber(uncroppedHeight)))
	}
	if !r.symbolSeen[symbolID] {
		r.symbolSeen[symbolID] = true
		var sb strings.Builder
		sb.WriteString(`<symbol id="` + symbolID + `"><image href="` + attr(dataURL) + `" preserveAspectRatio="none"`)
		if el.crop != nil {
			sb.WriteString(` width="` + jsNumber(uncroppedWidth) + `" height="` + jsNumber(uncroppedHeight) + `"`)
		} else {
			sb.WriteString(` width="100%" height="100%"`)
		}
		sb.WriteString(`/></symbol>`)
		r.symbols = append(r.symbols, sb.String())
	}
	cropX, cropY := 0.0, 0.0
	if el.crop != nil {
		cropX = el.crop.X / (el.crop.NaturalWidth / uncroppedWidth)
		cropY = el.crop.Y / (el.crop.NaturalHeight / uncroppedHeight)
	}
	pivotX := cx + cropX
	pivotY := cy + cropY
	w := &r.body
	var maskRef string
	if el.crop != nil {
		maskID := "mask-image-crop-" + safeID(el.id)
		fmt.Fprintf(w, `<mask id="%s" fill="#fff"><rect x="%s" y="%s" width="%s" height="%s"/></mask>`,
			maskID, jsNumber(cropX), jsNumber(cropY), jsNumber(width), jsNumber(height))
		maskRef = ` mask="url(#` + maskID + `)"`
	}
	// Excalidraw 0.18.1 also emits a rounded clipPath for images with
	// roundness, but attaches it as a namespaced attribute that browsers
	// ignore, so its exported images have square corners. Native output
	// matches what the official export shows.
	fmt.Fprintf(w, `<g%s transform="translate(%s %s) rotate(%s %s %s)">`,
		maskRef, jsNumber(offX-cropX), jsNumber(offY-cropY), jsNumber(degree), jsNumber(pivotX), jsNumber(pivotY))
	w.WriteString(`<use href="#` + symbolID + `"`)
	if r.opts.DarkMode && !strings.EqualFold(file.MimeType, "image/svg+xml") {
		w.WriteString(` filter="` + imageInvertFilter + `"`)
	}
	fmt.Fprintf(w, ` width="%s" height="%s" opacity="%s"`, jsNumber(width+cropX), jsNumber(height+cropY), jsNumber(opacity))
	if el.scale[0] != 1 || el.scale[1] != 1 {
		fmt.Fprintf(w, ` transform="translate(%s %s) scale(%s %s) translate(%s %s)"`,
			jsNumber(pivotX), jsNumber(pivotY), jsNumber(el.scale[0]), jsNumber(el.scale[1]), jsNumber(-pivotX), jsNumber(-pivotY))
	}
	w.WriteString(`/></g>`)
	return nil
}
