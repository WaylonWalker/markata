package plugins

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/logging"
	"github.com/WaylonWalker/markata/pkg/models"
	markatatemplates "github.com/WaylonWalker/markata/pkg/templates"

	xdraw "golang.org/x/image/draw"
)

// avatarDerivativeWidth covers the largest byline avatar (44 CSS px) at 2x
// device pixel ratio with a little headroom.
const avatarDerivativeWidth = 96

// avatarDerivativeDir is the output directory for generated avatars.
const avatarDerivativeDir = "assets/markata/avatars"

// avatarDerivative is one configured avatar and the small copy published
// for bylines.
type avatarDerivative struct {
	sourceFile string
	outputRel  string
	url        string
	// data is the encoded copy; nil when an up-to-date copy already exists.
	data []byte
}

var avatarImagesLog = logging.Component("static_assets").Phase("configure")

// planAvatarDerivatives finds configured site-local raster avatars wider than
// avatarDerivativeWidth (seo.author_image and [authors] avatars) and
// registers the derivative URL each template should use instead. Copies are
// encoded here, before templates render: an avatar that cannot be decoded,
// or an animated GIF, is logged and keeps its original URL.
func planAvatarDerivatives(config *lifecycle.Config) []avatarDerivative {
	modelsConfig, ok := config.Extra["models_config"].(*models.Config)
	if !ok || modelsConfig == nil {
		markatatemplates.SetAvatarDerivatives(nil)
		return nil
	}
	sources := []string{modelsConfig.SEO.AuthorImage}
	for id := range modelsConfig.Authors.Authors {
		if avatar := modelsConfig.Authors.Authors[id].Avatar; avatar != nil {
			sources = append(sources, *avatar)
		}
	}
	resolver := newImageDimensionResolver(config)
	siteURL := strings.TrimSuffix(modelsConfig.URL, "/")
	registry := map[string]string{}
	byFile := map[string]avatarDerivative{}
	skipped := map[string]bool{}
	for _, source := range sources {
		source = strings.TrimSpace(source)
		if source == "" {
			continue
		}
		local, ok := resolver.localPath(source)
		if !ok {
			// Bylines load the avatar eagerly; open its connection early.
			addAvatarPreconnect(config, modelsConfig, source)
			continue
		}
		if !isAvatarRaster(local) {
			continue
		}
		file, width := resolver.localFile(local)
		if file == "" || width <= avatarDerivativeWidth || skipped[file] {
			continue
		}
		derivative, seen := byFile[file]
		if !seen {
			name := strings.TrimSuffix(strings.ReplaceAll(local, "/", "-"), path.Ext(local))
			rel := avatarDerivativeDir + "/" + name + "-" + strconv.Itoa(avatarDerivativeWidth) + ".png"
			derivative = avatarDerivative{sourceFile: file, outputRel: rel, url: "/" + rel}
			if !avatarCopyCurrent(config.OutputDir, derivative) {
				data, err := resizeAvatar(file, avatarDerivativeWidth)
				if err != nil {
					avatarImagesLog.Warnf("avatar %s: keeping the original image: %v", source, err)
					skipped[file] = true
					continue
				}
				derivative.data = data
			}
			byFile[file] = derivative
		}
		registry[source] = derivative.url
		if strings.HasPrefix(source, "/") && siteURL != "" {
			registry[siteURL+source] = derivative.url
		}
	}
	markatatemplates.SetAvatarDerivatives(registry)
	planned := make([]avatarDerivative, 0, len(byFile))
	for _, derivative := range byFile {
		planned = append(planned, derivative)
	}
	sort.Slice(planned, func(i, j int) bool { return planned[i].outputRel < planned[j].outputRel })
	return planned
}

func isAvatarRaster(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case extPNG, extJPG, extJPEG, ".gif", extWebP:
		return true
	default:
		return false
	}
}

// avatarCopyCurrent reports whether a published copy is newer than its source.
func avatarCopyCurrent(outputDir string, derivative avatarDerivative) bool {
	if outputDir == "" {
		return false
	}
	sourceInfo, err := os.Stat(derivative.sourceFile)
	if err != nil {
		return false
	}
	targetInfo, err := os.Stat(filepath.Join(outputDir, filepath.FromSlash(derivative.outputRel)))
	return err == nil && !targetInfo.ModTime().Before(sourceInfo.ModTime())
}

// writeAvatarDerivatives publishes the copies encoded during planning. A copy
// that was already current needs no write.
func writeAvatarDerivatives(outputDir string, planned []avatarDerivative) error {
	for _, derivative := range planned {
		if derivative.data == nil {
			continue
		}
		target := filepath.Join(outputDir, filepath.FromSlash(derivative.outputRel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, derivative.data, 0o644); err != nil { //nolint:gosec // published images must be world-readable
			return fmt.Errorf("write avatar %s: %w", derivative.outputRel, err)
		}
	}
	return nil
}

func resizeAvatar(sourceFile string, width int) ([]byte, error) {
	file, err := os.Open(sourceFile)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	source, format, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("decode avatar %s: %w", sourceFile, err)
	}
	if format == "gif" {
		// A still copy would freeze an animated avatar; keep the original.
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		animation, err := gif.DecodeAll(file)
		if err != nil {
			return nil, fmt.Errorf("decode avatar %s: %w", sourceFile, err)
		}
		if len(animation.Image) > 1 {
			return nil, errAnimatedAvatar
		}
	}
	bounds := source.Bounds()
	height := bounds.Dy() * width / bounds.Dx()
	if height < 1 {
		height = 1
	}
	resized := image.NewNRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(resized, resized.Bounds(), source, bounds, xdraw.Src, nil)
	var encoded image.Image = resized
	if palette := avatarPalette(source); palette != nil {
		// Illustrated and pixel-art avatars often use few colors. Keeping the
		// source palette makes the PNG several times smaller.
		paletted := image.NewPaletted(resized.Bounds(), palette)
		draw.Draw(paletted, paletted.Bounds(), resized, image.Point{}, draw.Src)
		encoded = paletted
	}
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&out, encoded); err != nil {
		return nil, fmt.Errorf("encode avatar %s: %w", sourceFile, err)
	}
	return out.Bytes(), nil
}

// errAnimatedAvatar keeps an animated GIF avatar at its original URL.
var errAnimatedAvatar = errors.New("animated GIF")

// avatarPalette returns the source colors when there are at most 256 of them.
func avatarPalette(source image.Image) color.Palette {
	if paletted, ok := source.(*image.Paletted); ok {
		return paletted.Palette
	}
	seen := map[color.NRGBA]bool{}
	palette := color.Palette{}
	bounds := source.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c, ok := color.NRGBAModel.Convert(source.At(x, y)).(color.NRGBA)
			if !ok {
				return nil
			}
			if seen[c] {
				continue
			}
			if len(palette) == 256 {
				return nil
			}
			seen[c] = true
			palette = append(palette, c)
		}
	}
	return palette
}

// addAvatarPreconnect adds <link rel="preconnect"> for an avatar served from
// another origin, once per origin.
func addAvatarPreconnect(config *lifecycle.Config, modelsConfig *models.Config, source string) {
	u, err := url.Parse(source)
	if err != nil || u.Host == "" || (u.Scheme != schemeHTTPS && u.Scheme != schemeHTTP) {
		return
	}
	origin := u.Scheme + "://" + u.Host
	for _, link := range modelsConfig.Head.Link {
		if link.Rel == "preconnect" && strings.TrimSuffix(link.Href, "/") == origin {
			return
		}
	}
	modelsConfig.Head.Link = append(modelsConfig.Head.Link, models.LinkTag{Rel: "preconnect", Href: origin})
	config.Extra["head"] = modelsConfig.Head
}
