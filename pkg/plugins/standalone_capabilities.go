package plugins

import "sort"

// StandaloneSchemaVersion is the version of the existing standalone JSON result.
// New transports must not change this value without a compatibility plan.
const StandaloneSchemaVersion = 1

// StandaloneCapabilities describes the features of the shared standalone
// renderer, independent of any CLI, Python, HTTP, or WASM transport.
//
// Capabilities describe the implementation, not the options selected for a
// particular render. In particular, local bundled assets do not imply that
// authored images or links are free of external dependencies.
type StandaloneCapabilities struct {
	SchemaVersion       int                 `json:"schema_version"`
	Renderer            string              `json:"renderer"`
	Formats             []string            `json:"formats"`
	Options             []string            `json:"options"`
	Features            []string            `json:"features"`
	DiagramModes        map[string][]string `json:"diagram_modes"`
	AssetModes          []string            `json:"asset_modes"`
	LoadsSiteConfig     bool                `json:"loads_site_config"`
	ExternalURLAudit    bool                `json:"external_url_audit"`
	KubernetesLabsModes []string            `json:"kubernetes_labs_modes,omitempty"`
	ChartTableModes     []string            `json:"chart_table_modes,omitempty"`
	// SiteOnlyFeatures need other site posts or site configuration. Their
	// syntax renders as plain text or links instead of raw Markdown.
	SiteOnlyFeatures []string `json:"site_only_features"`
}

// GetStandaloneCapabilities returns a fresh, deterministic description of the
// currently implemented standalone renderer. Keep this conservative: only
// advertise behavior supported by RenderStandalone, not the full site builder.
func GetStandaloneCapabilities() StandaloneCapabilities {
	features := []string{
		standaloneFeatureAdmonitions, "anchors", featureFenceChartJS, "checklists", standaloneFeatureCode,
		"figures", "kubernetes_labs", featureFenceMermaid, standaloneFeatureRoads, standaloneFeatureScrolly,
		standaloneFeatureSTLModel, standaloneFeature3MFModel, "tables", standaloneFeatureTabs,
		standaloneFeatureCSV, standaloneFeatureContributionGraph, standaloneFeatureDetails,
		standaloneFeatureEmbedCards, standaloneFeatureGitHubAlerts, standaloneFeatureQR,
		standaloneFeatureSiteOnly, standaloneFeatureVideo, standaloneFeatureYouTube,
	}
	diagramModes := map[string][]string{
		featureFenceChartJS: {mermaidModeClient},
		featureFenceMermaid: availableMermaidModes(),
	}
	if modes := availableExcalidrawModes(); len(modes) > 0 {
		features = append(features, "excalidraw")
		diagramModes["excalidraw"] = modes
	}
	sort.Strings(features)
	return StandaloneCapabilities{
		SchemaVersion:       StandaloneSchemaVersion,
		Renderer:            "markata-standalone",
		Formats:             []string{"html_fragment"},
		Options:             []string{"asset_base", "inline_assets", "unsafe", "mermaid_mode", "kubernetes_labs", "chart_table", "safe_attrs", "safe_data_attrs", "safe_id_prefix", "video_hosts", "id_prefix"},
		Features:            features,
		DiagramModes:        diagramModes,
		AssetModes:          []string{"inline", "linked"},
		LoadsSiteConfig:     false,
		ExternalURLAudit:    false,
		KubernetesLabsModes: []string{labModeOff, labModeStatic, labModeInteractive},
		ChartTableModes:     []string{standaloneChartTableAuto, standaloneChartTableOpen, standaloneChartTableClosed},
		SiteOnlyFeatures:    append([]string(nil), standaloneSiteOnlyFeatures...),
	}
}
