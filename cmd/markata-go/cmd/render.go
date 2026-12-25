package cmd

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/WaylonWalker/markata/pkg/editorworkspace"
	"github.com/WaylonWalker/markata/pkg/plugins"
	"github.com/WaylonWalker/markata/pkg/renderprotocol"

	"github.com/spf13/cobra"
)

// renderCommandName is the standalone render command, which never depends on
// the selected site directory.
const renderCommandName = "render"

func newRenderCommand() *cobra.Command {
	var options plugins.StandaloneOptions
	var jsonOutput bool
	var appearance bool
	var workspaceRoot string
	var capabilities bool
	var stdio bool
	var assetsOnly bool
	var features []string
	cmd := &cobra.Command{
		Use: renderCommandName, Short: "Render Markdown from stdin without a site build",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("features") && !assetsOnly {
				return fmt.Errorf("--features requires --assets-only")
			}
			if stdio {
				if stdioHasConflictingFlags(cmd, appearance, capabilities, jsonOutput) {
					return fmt.Errorf("--stdio takes per-request JSON options and cannot be combined with other render mode flags")
				}
				if cmd.Flags().Changed("workspace") {
					workspace, err := editorworkspace.New(workspaceRoot)
					if err != nil {
						return err
					}
					options.Config, err = workspace.Config()
					if err != nil {
						return err
					}
				}
				return renderprotocol.ServeWithOptions(cmd.InOrStdin(), cmd.OutOrStdout(), options)
			}
			if assetsOnly && (appearance || capabilities) {
				return fmt.Errorf("--assets-only cannot be combined with --appearance or --capabilities")
			}
			if capabilities {
				if appearance || cmd.Flags().Changed("workspace") {
					return fmt.Errorf("--capabilities cannot be combined with --appearance or --workspace")
				}
				return json.NewEncoder(cmd.OutOrStdout()).Encode(plugins.GetStandaloneCapabilities())
			}
			if cmd.Flags().Changed("workspace") {
				workspace, err := editorworkspace.New(workspaceRoot)
				if err != nil {
					return err
				}
				options.Config, err = workspace.Config()
				if err != nil {
					return err
				}
			}
			if assetsOnly {
				result, err := plugins.StandaloneAssets(features, options)
				if err != nil {
					return err
				}
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
			}
			if appearance {
				result, err := plugins.BuildStandaloneAppearanceForSite(options.Config, workspaceRoot)
				if err != nil {
					return err
				}
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
			}
			if cmd.Flags().Changed("video-hosts") && options.VideoHosts == nil {
				options.VideoHosts = []string{} // an empty list allows no host
			}
			source, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return fmt.Errorf("read markdown: %w", err)
			}
			result, err := plugins.RenderStandalone(string(source), options)
			if err != nil {
				return err
			}
			if jsonOutput {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), result.HTML)
			return err
		},
	}
	cmd.Flags().StringVar(&workspaceRoot, "workspace", "", "apply site configuration from this workspace")
	cmd.Flags().BoolVar(&stdio, "stdio", false, "Keep rendering JSON Lines requests from stdin until EOF or shutdown")
	cmd.Flags().BoolVar(&capabilities, "capabilities", false, "Describe supported standalone render features and modes as JSON")
	cmd.Flags().BoolVar(&appearance, "appearance", false, "Return reusable appearance controls and bundled assets as JSON")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Return HTML, feature signals and asset manifest as JSON")
	cmd.Flags().BoolVar(&options.InlineAssets, "inline-assets", false, "Inline bundled CSS/JS in asset tags including vendored browser libraries")
	cmd.Flags().BoolVar(&options.Unsafe, "unsafe", false, "Allow raw authored HTML (trusted input only)")
	cmd.Flags().StringVar(&options.AssetBase, "asset-base", "/markata-assets", "URL prefix for serving manifest assets")
	cmd.Flags().StringVar(&options.MermaidMode, "mermaid-mode", "", "Mermaid rendering: go (default, native SVG) or client (browser)")
	cmd.Flags().StringVar(&options.KubernetesLabs, "kubernetes-labs", "off", "Kubernetes labs: off (default), static, or experimental interactive")
	cmd.Flags().BoolVar(&options.SafeAttrs, "safe-attrs", false, "Limit authored attributes to id, class, role, title, aria-* and data-*, and link/image URLs to safe schemes (untrusted authors)")
	cmd.Flags().StringSliceVar(&options.SafeDataAttrs, "safe-data-attrs", nil, "Comma-separated extra data-* attribute names authors may write when raw HTML is off (component data attributes are always allowed)")
	cmd.Flags().StringVar(&options.SafeIDPrefix, "safe-id-prefix", "", "With --safe-attrs, prefix authored and heading IDs (for example user-content-) so they cannot clobber page IDs")
	cmd.Flags().StringSliceVar(&options.VideoHosts, "video-hosts", nil, "Comma-separated hosts whose video URLs may play (host, host:port, .example.com for subdomains, 'self' for relative URLs); other videos become links. Empty allows none")
	cmd.Flags().StringVar(&options.IDPrefix, "id-prefix", "", "Prefix every generated id and reference, e.g. note-42- (letter, then letters, digits, - or _)")
	cmd.Flags().StringVar(&options.ChartTable, "chart-table", "auto", "Chart data table: auto (open until the chart draws), open, or closed (hidden without JS)")
	cmd.Flags().BoolVar(&assetsOnly, "assets-only", false, "Return the reusable assets for --features as JSON without reading stdin")
	cmd.Flags().StringSliceVar(&features, "features", nil, "Standalone features for --assets-only, comma separated (see --capabilities)")
	return cmd
}

func stdioHasConflictingFlags(cmd *cobra.Command, appearance, capabilities, jsonOutput bool) bool {
	return appearance || capabilities || jsonOutput ||
		cmd.Flags().Changed("assets-only") ||
		cmd.Flags().Changed("chart-table") ||
		cmd.Flags().Changed("inline-assets") ||
		cmd.Flags().Changed("asset-base") ||
		cmd.Flags().Changed("unsafe") ||
		cmd.Flags().Changed("mermaid-mode") ||
		cmd.Flags().Changed("kubernetes-labs") ||
		cmd.Flags().Changed("safe-attrs") ||
		cmd.Flags().Changed("safe-data-attrs") ||
		cmd.Flags().Changed("safe-id-prefix") ||
		cmd.Flags().Changed("video-hosts") ||
		cmd.Flags().Changed("id-prefix")
}

func init() { rootCmd.AddCommand(newRenderCommand()) }
