//go:build drawio_experimental && !js

package visualizations

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"
)

// selectDrawioPage keeps decompression and page selection outside the JS runtime.
// This is an experiment, not a complete untrusted XML validation boundary.
func selectDrawioPage(source string, page int) (string, error) {
	if len(source) == 0 || len(source) > drawioMaxBytes || page < 0 {
		return "", errors.New("invalid source size or page")
	}
	if err := inspectDrawioXML(source); err != nil {
		return "", err
	}
	var doc struct {
		XMLName xml.Name
		Pages   []struct {
			Body string `xml:",innerxml"`
		} `xml:"diagram"`
	}
	if err := xml.Unmarshal([]byte(source), &doc); err != nil {
		return "", fmt.Errorf("decode diagram XML: %w", err)
	}
	switch doc.XMLName.Local {
	case "mxGraphModel":
		if page != 0 {
			return "", errors.New("page index out of range")
		}
		return validateDrawioModel(source)
	case "mxfile":
		if page >= len(doc.Pages) {
			return "", errors.New("page index out of range")
		}
	default:
		return "", fmt.Errorf("unsupported diagram root %q", doc.XMLName.Local)
	}
	body := strings.TrimSpace(doc.Pages[page].Body)
	if strings.HasPrefix(body, "<") {
		return validateDrawioModel(body)
	}
	packed, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return "", fmt.Errorf("decode compressed diagram base64: %w", err)
	}
	r := flate.NewReader(bytes.NewReader(packed))
	defer r.Close()
	encoded, err := io.ReadAll(io.LimitReader(r, drawioMaxBytes+1))
	if err != nil {
		return "", fmt.Errorf("inflate diagram: %w", err)
	}
	if len(encoded) > drawioMaxBytes {
		return "", errors.New("inflated diagram exceeds size limit")
	}
	decoded, err := url.PathUnescape(string(encoded))
	if err != nil {
		return "", fmt.Errorf("decode diagram URI: %w", err)
	}
	return validateDrawioModel(decoded)
}

// inspectDrawioXML checks the complete document before decoding or passing it
// to the renderer. This bounds both the wrapper and the selected graph.
func inspectDrawioXML(source string) error {
	if !utf8.ValidString(source) || len(source) > drawioMaxBytes {
		return errors.New("invalid diagram encoding or size")
	}
	d := xml.NewDecoder(strings.NewReader(source))
	depth, elements, roots := 0, 0, 0
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("decode diagram XML: %w", err)
		}
		switch token := t.(type) {
		case xml.Directive:
			return errors.New("diagram XML directives are not supported")
		case xml.ProcInst:
			if token.Target != "xml" || roots != 0 {
				return errors.New("diagram XML processing instruction is not supported")
			}
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
			elements++
			if roots > 1 || depth > 64 || elements > 10000 || len(token.Attr) > 128 {
				return errors.New("diagram XML exceeds structural limits")
			}
			for _, attr := range token.Attr {
				if len(attr.Value) > 16384 {
					return errors.New("diagram XML attribute exceeds size limit")
				}
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(token)) != "" {
				return errors.New("text outside diagram XML root")
			}
		}
	}
	if roots != 1 || depth != 0 {
		return errors.New("expected one complete diagram XML root")
	}
	return nil
}

type drawioCell struct {
	XMLName xml.Name
	ID      string      `xml:"id,attr"`
	Parent  string      `xml:"parent,attr"`
	Link    string      `xml:"link,attr"`
	Style   string      `xml:"style,attr"`
	Cell    *drawioCell `xml:"mxCell"`
}

func validateDrawioModel(source string) (string, error) {
	if err := inspectDrawioXML(source); err != nil {
		return "", err
	}
	var graph struct {
		XMLName xml.Name `xml:"mxGraphModel"`
		Root    *struct {
			Cells []drawioCell `xml:",any"`
		} `xml:"root"`
	}
	if err := xml.Unmarshal([]byte(source), &graph); err != nil {
		return "", fmt.Errorf("decode graph model: %w", err)
	}
	if graph.Root == nil || len(graph.Root.Cells) == 0 || len(graph.Root.Cells) > 1024 {
		return "", errors.New("diagram must contain 1..1024 graph cells")
	}
	parents := make(map[string]string, len(graph.Root.Cells))
	for _, node := range graph.Root.Cells {
		cell := node
		switch node.XMLName.Local {
		case "mxCell":
		case "object", "UserObject":
			if node.Cell == nil {
				return "", errors.New("diagram object has no mxCell")
			}
			cell = *node.Cell
			if node.ID != "" {
				cell.ID = node.ID
			}
		default:
			return "", fmt.Errorf("unsupported graph element %q", node.XMLName.Local)
		}
		if cell.ID == "" || len(cell.ID) > 256 {
			return "", errors.New("invalid diagram cell ID")
		}
		if _, exists := parents[cell.ID]; exists {
			return "", fmt.Errorf("duplicate diagram cell %q", cell.ID)
		}
		style := strings.ToLower(cell.Style)
		if cell.Link != "" || node.Link != "" || strings.Contains(style, "image=") || strings.Contains(style, "shape=image") {
			return "", errors.New("linked elements and images are not supported in static Draw.io diagrams")
		}
		parents[cell.ID] = cell.Parent
	}
	for id := range parents {
		for parent, depth := parents[id], 0; parent != ""; depth++ {
			next, exists := parents[parent]
			if !exists || parent == id || depth >= 64 {
				return "", fmt.Errorf("invalid or cyclic diagram parent chain for cell %q", id)
			}
			parent = next
		}
	}
	return source, nil
}
