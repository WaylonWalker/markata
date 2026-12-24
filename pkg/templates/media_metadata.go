package templates

import (
	"sync"

	"github.com/flosch/pongo2/v6"
)

// avatarRegistry maps a configured avatar URL to a small derivative that the
// image_optimization plugin publishes. Bylines show avatars at 36-44 CSS px,
// so serving the full-size source wastes bytes on every post.
var (
	avatarRegistry   map[string]string
	avatarRegistryMu sync.RWMutex
)

// SetAvatarDerivatives replaces the avatar URL -> derivative URL mapping.
func SetAvatarDerivatives(derivatives map[string]string) {
	avatarRegistryMu.Lock()
	defer avatarRegistryMu.Unlock()
	avatarRegistry = make(map[string]string, len(derivatives))
	for source, derived := range derivatives {
		avatarRegistry[source] = derived
	}
}

// AvatarDerivative returns the small derivative URL for an avatar, if any.
func AvatarDerivative(source string) (string, bool) {
	avatarRegistryMu.RLock()
	defer avatarRegistryMu.RUnlock()
	derived, ok := avatarRegistry[source]
	return derived, ok
}

// filterAvatarSrc returns the published small derivative of an avatar, or
// the original URL when none exists.
// Usage: <img src="{{ config.seo.author_image | avatar_src }}">
func filterAvatarSrc(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	source := in.String()
	if derived, ok := AvatarDerivative(source); ok {
		return pongo2.AsValue(derived), nil
	}
	return in, nil
}

// imageDimensionLookup resolves intrinsic image sizes from build-time
// metadata (URL parameters or site-local files). Plugins install it.
var (
	imageDimensionLookup   func(string) (width, height int, ok bool)
	imageDimensionLookupMu sync.RWMutex
)

// SetImageDimensionLookup installs the build-time image metadata lookup used
// by the media_height filter. Pass nil to fall back to URL parameters only.
func SetImageDimensionLookup(lookup func(string) (width, height int, ok bool)) {
	imageDimensionLookupMu.Lock()
	defer imageDimensionLookupMu.Unlock()
	imageDimensionLookup = lookup
}

// MediaHeight returns the rendered height of an image shown at width, when
// its intrinsic size is known. It never fetches the image.
func MediaHeight(raw string, width int) (int, bool) {
	if width <= 0 {
		return 0, false
	}
	w, h, ok := MediaDimensionsFromURL(raw)
	if !ok || w <= 0 || h <= 0 {
		imageDimensionLookupMu.RLock()
		lookup := imageDimensionLookup
		imageDimensionLookupMu.RUnlock()
		if lookup == nil {
			return 0, false
		}
		if w, h, ok = lookup(raw); !ok || w <= 0 || h <= 0 {
			return 0, false
		}
	}
	return (h*width + w/2) / w, true
}

// filterMediaHeight returns the height matching a display width, or "" when
// the image's size is unknown, so templates can emit width and height.
// Usage: {% with src|media_height:600 as h %}{% if h %} height="{{ h }}"{% endif %}{% endwith %}
func filterMediaHeight(in, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	if height, ok := MediaHeight(in.String(), param.Integer()); ok {
		return pongo2.AsValue(height), nil
	}
	return pongo2.AsValue(""), nil
}
