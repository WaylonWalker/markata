package cmd

import (
	"encoding/json"
	"io"
	"sort"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// cliInventoryEntry is machine-readable command metadata, not a claim that a
// command's runtime behavior, documentation or error paths have passed audit.
type cliInventoryEntry struct {
	Path        string             `json:"path"`
	Usage       string             `json:"usage"`
	Summary     string             `json:"summary"`
	Aliases     []string           `json:"aliases,omitempty"`
	Hidden      bool               `json:"hidden"`
	Deprecated  string             `json:"deprecated,omitempty"`
	Runnable    bool               `json:"runnable"`
	ArgsChecked bool               `json:"args_validator_registered"`
	Examples    string             `json:"examples,omitempty"`
	Flags       []cliInventoryFlag `json:"flags"`
}

type cliInventoryFlag struct {
	Name        string `json:"name"`
	Shorthand   string `json:"shorthand,omitempty"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Default     string `json:"default"`
	Inherited   bool   `json:"inherited"`
	Hidden      bool   `json:"hidden"`
	Deprecated  string `json:"deprecated,omitempty"`
}

var cliInventoryCmd = &cobra.Command{
	Use:   "inventory",
	Short: "Print the recursive CLI command and flag inventory as JSON",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return writeCLIInventory(cmd.OutOrStdout(), cmd.Root())
	},
}

func init() {
	group := &cobra.Command{
		Use:   "cli",
		Short: "Inspect the installed CLI",
	}
	group.AddCommand(cliInventoryCmd)
	rootCmd.AddCommand(group)
}

// cliCommandInventory traverses the actual registered commands, including
// hidden commands. Flag defaults are declaration defaults, not live values.
//
// The traversal reads each command's own flag sets and its parents'
// persistent flag sets directly. It must not call cobra helpers such as
// LocalFlags, InheritedFlags or InitDefaultHelpFlag: those merge parent
// persistent flags into every visited command's Flags() set and so mutate
// the global command tree for the rest of the process.
func cliCommandInventory(root *cobra.Command) []cliInventoryEntry {
	result := make([]cliInventoryEntry, 0)
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		entry := cliInventoryEntry{
			Path:        cmd.CommandPath(),
			Usage:       cmd.UseLine(),
			Summary:     cmd.Short,
			Aliases:     cmd.Aliases,
			Hidden:      cmd.Hidden,
			Deprecated:  cmd.Deprecated,
			Runnable:    cmd.Runnable(),
			ArgsChecked: cmd.Args != nil,
			Examples:    cmd.Example,
			Flags:       cliCommandFlags(cmd),
		}
		result = append(result, entry)
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(root)
	return result
}

// cliCommandFlags lists a command's local flags followed by the persistent
// flags it inherits, without modifying any flag set.
func cliCommandFlags(cmd *cobra.Command) []cliInventoryFlag {
	// Persistent flags of the parents, nearest parent first, so a closer
	// declaration shadows a farther one exactly as cobra resolves them.
	parents := make(map[string]*pflag.Flag)
	var parentOrder []*pflag.Flag
	for parent := cmd.Parent(); parent != nil; parent = parent.Parent() {
		parent.PersistentFlags().VisitAll(func(flag *pflag.Flag) {
			if _, seen := parents[flag.Name]; !seen {
				parents[flag.Name] = flag
				parentOrder = append(parentOrder, flag)
			}
		})
	}

	// Local flags: the command's own flags and persistent flags. A previous
	// execution may already have merged parent persistent flags into Flags();
	// those are the same *pflag.Flag values and are skipped here.
	local := make(map[string]*pflag.Flag)
	addLocal := func(flag *pflag.Flag) {
		if _, seen := local[flag.Name]; seen || parents[flag.Name] == flag {
			return
		}
		local[flag.Name] = flag
	}
	cmd.Flags().VisitAll(addLocal)
	cmd.PersistentFlags().VisitAll(addLocal)

	flags := make([]cliInventoryFlag, 0, len(local)+len(parentOrder)+1)
	for _, name := range sortedFlagNames(local) {
		flags = append(flags, newCLIInventoryFlag(local[name], false))
	}
	inherited := make(map[string]*pflag.Flag, len(parentOrder))
	for _, flag := range parentOrder {
		if _, shadowed := local[flag.Name]; !shadowed {
			inherited[flag.Name] = flag
		}
	}
	for _, name := range sortedFlagNames(inherited) {
		flags = append(flags, newCLIInventoryFlag(inherited[name], true))
	}

	// cobra adds --help to a command only when it executes. Report the
	// flag it would add unless the command declares its own help flag.
	if local[cliHelpFlagName] == nil && inherited[cliHelpFlagName] == nil {
		help := pflag.NewFlagSet(cmd.DisplayName(), pflag.ContinueOnError)
		help.BoolP(cliHelpFlagName, "h", false, "help for "+cmd.DisplayName())
		flags = append(flags, newCLIInventoryFlag(help.Lookup(cliHelpFlagName), false))
	}
	return flags
}

const cliHelpFlagName = "help"

func newCLIInventoryFlag(flag *pflag.Flag, inherited bool) cliInventoryFlag {
	return cliInventoryFlag{
		Name:        flag.Name,
		Shorthand:   flag.Shorthand,
		Type:        flag.Value.Type(),
		Description: flag.Usage,
		Default:     flag.DefValue,
		Inherited:   inherited,
		Hidden:      flag.Hidden,
		Deprecated:  flag.Deprecated,
	}
}

func sortedFlagNames(flags map[string]*pflag.Flag) []string {
	names := make([]string, 0, len(flags))
	for name := range flags {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func writeCLIInventory(out io.Writer, root *cobra.Command) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(cliCommandInventory(root))
}
