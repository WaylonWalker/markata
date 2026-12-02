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
		return source, nil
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

func validateDrawioModel(source string) (string, error) {
	if !utf8.ValidString(source) || len(source) > drawioMaxBytes {
		return "", errors.New("invalid graph model encoding or size")
	}
	var root struct {
		XMLName xml.Name `xml:"mxGraphModel"`
	}
	if err := xml.Unmarshal([]byte(source), &root); err != nil {
		return "", fmt.Errorf("decode graph model: %w", err)
	}
	return source, nil
}
