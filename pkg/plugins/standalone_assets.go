package plugins

import (
	"errors"
	"fmt"
	"strings"

	"github.com/WaylonWalker/markata/pkg/models"
)

// Standalone chart table modes select the initial state of chart data fallbacks.
const (
	standaloneChartTableAuto   = "auto"
	standaloneChartTableOpen   = "open"
	standaloneChartTableClosed = "closed"
)

// standaloneMermaidLibrary is the vendored client-side Mermaid bundle.
const standaloneMermaidLibrary = "assets/vendor/mermaid/mermaid.min.js"

// ErrUnknownStandaloneFeature reports an asset query for a feature the
// standalone renderer does not advertise in its capabilities.
var ErrUnknownStandaloneFeature = errors.New("unknown standalone feature")

// standaloneChartDataDisplay maps the chart_table option to the chartjs
// plugin's data_display value. "auto" follows supplied site configuration,
// so workspace previews match the site build; without configuration it is
// closed. A chart's own data_display key still overrides the result.
func standaloneChartDataDisplay(options StandaloneOptions) (string, error) {
	switch options.ChartTable {
	case standaloneChartTableOpen:
		return chartDataOpen, nil
	case standaloneChartTableClosed:
		return chartDataCollapsed, nil
	case "", standaloneChartTableAuto:
		if options.Config == nil {
			return chartDataCollapsed, nil
		}
		if raw, ok := options.Config.Extra["chartjs"].(map[string]interface{}); ok {
			display, set, err := chartDataDisplaySetting(raw)
			if err != nil {
				return "", err
			}
			if set {
				return display, nil
			}
		}
		return models.NewChartJSConfig().DataDisplay, nil
	default:
		return "", fmt.Errorf("unsupported standalone chart table mode %q (want auto, open, or closed)", options.ChartTable)
	}
}

// StandaloneAssets returns the reusable assets a page needs for the named
// standalone features, without rendering Markdown. The result has the render
// result's shape with empty HTML. Its assets equal those of any render whose
// true features are the same set and whose options match, minus that render's
// per-document generated initializer scripts.
//
// Valid feature names are GetStandaloneCapabilities().Features. An unknown
// name returns an error wrapping ErrUnknownStandaloneFeature that lists them.
func StandaloneAssets(features []string, options StandaloneOptions) (*StandaloneResult, error) {
	if err := validateStandaloneKubernetesLabs(options.KubernetesLabs); err != nil {
		return nil, err
	}
	mermaidMode, err := standaloneMermaidMode(options)
	if err != nil {
		return nil, err
	}
	valid := GetStandaloneCapabilities().Features
	selected := make(map[string]bool, len(valid))
	for _, name := range valid {
		selected[name] = false
	}
	for _, name := range features {
		if _, ok := selected[name]; !ok {
			return nil, fmt.Errorf("%w %q; valid features: %s", ErrUnknownStandaloneFeature, name, strings.Join(valid, ", "))
		}
		selected[name] = true
	}
	r := &StandaloneResult{
		SchemaVersion: StandaloneSchemaVersion, Features: selected, Assets: []RenderAsset{}, ExternalURLs: []string{},
		omitAssetContent: options.OmitAssetContent, inlineAssets: options.InlineAssets,
	}
	// Diagram libraries precede presentation assets here exactly as
	// renderDiagrams collects them before addPresentationAssets runs.
	if selected[featureFenceMermaid] && mermaidMode == mermaidModeClient {
		if err := r.addBundled(standaloneMermaidLibrary, standaloneScriptKind, "body_end"); err != nil {
			return nil, err
		}
	}
	if selected[featureFenceChartJS] {
		library := strings.TrimPrefix(chartLibraryURL(NewChartJSPlugin().config.CDNURL), "/")
		if err := r.addBundled(library, standaloneScriptKind, "body_end"); err != nil {
			return nil, err
		}
	}
	if err := r.addPresentationAssets(); err != nil {
		return nil, err
	}
	if err := r.addLabFeatureAssets(options); err != nil {
		return nil, err
	}
	r.writeTags(options)
	return r, nil
}
