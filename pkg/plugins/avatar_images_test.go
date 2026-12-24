package plugins

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	markatatemplates "github.com/WaylonWalker/markata/pkg/templates"
)

func writeTestPNG(t *testing.T, path string, size int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, color.NRGBA{R: byte(x % 256), G: byte(y % 256), B: byte((x ^ y) % 256), A: 255}) //nolint:gosec // values are reduced modulo 256
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

func TestAvatarDerivativesShrinkLargeLocalAvatars(t *testing.T) {
	dir := t.TempDir()
	static := filepath.Join(dir, "static")
	if err := os.MkdirAll(static, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestPNG(t, filepath.Join(static, "me.png"), 512)
	writeTestPNG(t, filepath.Join(static, "small.png"), 48)

	small := "/small.png"
	modelsConfig := &models.Config{URL: "https://example.com/"}
	modelsConfig.SEO.AuthorImage = "https://example.com/me.png"
	modelsConfig.Authors.Authors = map[string]models.Author{"tiny": {Avatar: &small}}
	config := &lifecycle.Config{ContentDir: dir, OutputDir: filepath.Join(dir, "output"), Extra: map[string]interface{}{
		"url": "https://example.com", "models_config": modelsConfig,
	}}

	planned := planAvatarDerivatives(config)
	t.Cleanup(func() { markatatemplates.SetAvatarDerivatives(nil) })
	if len(planned) != 1 {
		t.Fatalf("want one derivative (small avatars stay as they are), got %+v", planned)
	}
	derived, ok := markatatemplates.AvatarDerivative("https://example.com/me.png")
	if !ok || derived != "/assets/markata/avatars/me-96.png" {
		t.Fatalf("derivative = %q, %v", derived, ok)
	}
	if _, ok := markatatemplates.AvatarDerivative(small); ok {
		t.Fatal("an avatar already smaller than the derivative must keep its URL")
	}
	if err := writeAvatarDerivatives(config.OutputDir, planned); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(filepath.Join(config.OutputDir, "assets", "markata", "avatars", "me-96.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got, err := png.DecodeConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != avatarDerivativeWidth || got.Height != avatarDerivativeWidth {
		t.Fatalf("derivative is %dx%d", got.Width, got.Height)
	}
}

func TestAvatarFromAnotherOriginGetsOnePreconnect(t *testing.T) {
	remote := "https://images.example.net/me.png?w=512"
	modelsConfig := &models.Config{URL: "https://example.com"}
	modelsConfig.SEO.AuthorImage = remote
	modelsConfig.Authors.Authors = map[string]models.Author{"a": {Avatar: &remote}}
	config := &lifecycle.Config{ContentDir: t.TempDir(), Extra: map[string]interface{}{"url": "https://example.com", "models_config": modelsConfig}}
	planAvatarDerivatives(config)
	planAvatarDerivatives(config) // a serve rebuild must not duplicate it
	t.Cleanup(func() { markatatemplates.SetAvatarDerivatives(nil) })
	if len(modelsConfig.Head.Link) != 1 || modelsConfig.Head.Link[0] != (models.LinkTag{Rel: "preconnect", Href: "https://images.example.net"}) {
		t.Fatalf("head links = %+v", modelsConfig.Head.Link)
	}
}

func TestAvatarDerivativesSkipUndecodableAndAnimatedAvatars(t *testing.T) {
	dir := t.TempDir()
	static := filepath.Join(dir, "static")
	if err := os.MkdirAll(static, 0o755); err != nil {
		t.Fatal(err)
	}
	// A valid PNG header with a truncated body: DecodeConfig succeeds, Decode fails.
	writeTestPNG(t, filepath.Join(static, "full.png"), 512)
	data, err := os.ReadFile(filepath.Join(static, "full.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(static, "broken.png"), data[:200], 0o600); err != nil { //nolint:gosec // fixture inside t.TempDir
		t.Fatal(err)
	}
	palette := color.Palette{color.Black, color.White}
	animation := &gif.GIF{}
	for i := 0; i < 2; i++ {
		animation.Image = append(animation.Image, image.NewPaletted(image.Rect(0, 0, 200, 200), palette))
		animation.Delay = append(animation.Delay, 10)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, animation); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(static, "wave.gif"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	broken, wave := "/broken.png", "/wave.gif"
	modelsConfig := &models.Config{URL: "https://example.com"}
	modelsConfig.Authors.Authors = map[string]models.Author{"a": {Avatar: &broken}, "b": {Avatar: &wave}}
	config := &lifecycle.Config{ContentDir: dir, OutputDir: filepath.Join(dir, "output"), Extra: map[string]interface{}{
		"url": "https://example.com", "models_config": modelsConfig,
	}}
	planned := planAvatarDerivatives(config)
	t.Cleanup(func() { markatatemplates.SetAvatarDerivatives(nil) })
	if len(planned) != 0 {
		t.Fatalf("undecodable and animated avatars must not get copies: %+v", planned)
	}
	for _, source := range []string{broken, wave} {
		if derived, ok := markatatemplates.AvatarDerivative(source); ok {
			t.Fatalf("%s must keep its original URL, got %q", source, derived)
		}
	}
	if err := writeAvatarDerivatives(config.OutputDir, planned); err != nil {
		t.Fatal(err)
	}
}
