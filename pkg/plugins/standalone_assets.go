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

// standaloneChartTable is the chartjs disclosure policy for one standalone render.
type standaloneChartTable struct {
	display   string // initial state: chartDataOpen or chartDataCollapsed
	afterInit string // what successful Chart.js initialization does
}

// standaloneChartDataDisplay maps the chart_table option to the chartjs
// plugin's settings. A chart's own data_display key overrides all of them.
//
//   - "auto" (default): the table starts as the supplied site configuration's
//     data_display says (open without one), so readers without JavaScript keep
//     the data; successful Chart.js initialization collapses it.
//   - "open": the table starts open and stays open.
//   - "closed": the table starts closed, which hides data when scripts don't run.
func standaloneChartDataDisplay(options StandaloneOptions) (standaloneChartTable, error) {
	switch options.ChartTable {
	case standaloneChartTableOpen:
		return standaloneChartTable{chartDataOpen, chartAfterInitKeep}, nil
	case standaloneChartTableClosed:
		return standaloneChartTable{chartDataCollapsed, chartAfterInitCollapse}, nil
	case "", standaloneChartTableAuto:
		table := standaloneChartTable{models.NewChartJSConfig().DataDisplay, chartAfterInitCollapse}
		if options.Config == nil {
			return table, nil
		}
		if raw, ok := options.Config.Extra["chartjs"].(map[string]interface{}); ok {
			display, set, err := chartDataDisplaySetting(raw)
			if err != nil {
				return standaloneChartTable{}, err
			}
			if set {
				table.display = display
			}
		}
		return table, nil
	default:
		return standaloneChartTable{}, fmt.Errorf("unsupported standalone chart table mode %q (want auto, open, or closed)", options.ChartTable)
	}
}

// standaloneChartLibrary is the bundled Chart.js asset ID that standalone
// chart initializers load.
func standaloneChartLibrary() string {
	return strings.TrimPrefix(chartLibraryURL(models.NewChartJSConfig().CDNURL), "/")
}

// addDiagramLibrary appends the reusable browser library a diagram feature
// needs. Rendering calls it when a document uses the feature; asset queries
// call it for requested features. Mermaid needs a library only in client mode.
func (r *StandaloneResult) addDiagramLibrary(feature, mermaidMode string) error {
	switch feature {
	case featureFenceMermaid:
		if mermaidMode != mermaidModeClient {
			return nil
		}
		return r.addBundled(standaloneMermaidLibrary, standaloneScriptKind, "body_end")
	case featureFenceChartJS:
		return r.addBundled(standaloneChartLibrary(), standaloneScriptKind, "body_end")
	}
	return nil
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
	// id_prefix never changes assets either; it is validated like a render.
	if err := validateStandaloneRenderOptions(options); err != nil {
		return nil, err
	}
	// chart_table does not change assets, but hosts may share one option set
	// between renders and asset queries, so it is validated the same way.
	if _, err := standaloneChartDataDisplay(options); err != nil {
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
	// Diagram libraries precede presentation assets, in renderDiagrams order
	// (Mermaid, then Chart.js), as rendering collects them first.
	for _, feature := range []string{featureFenceMermaid, featureFenceChartJS} {
		if selected[feature] {
			if err := r.addDiagramLibrary(feature, mermaidMode); err != nil {
				return nil, err
			}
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
