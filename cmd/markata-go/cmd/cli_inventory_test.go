package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestCLIInventoryRecursiveContract(t *testing.T) {
	root := &cobra.Command{Use: "test-cli", Short: "Fixture CLI"}
	root.PersistentFlags().Bool("global-option", false, "global option")
	group := &cobra.Command{Use: "group", Short: "Fixture group"}
	leaf := &cobra.Command{
		Use:     "leaf <name>",
		Short:   "Fixture leaf",
		Aliases: []string{"other"},
		Hidden:  true,
		Args:    cobra.ExactArgs(1),
		Run:     func(*cobra.Command, []string) {},
	}
	leaf.Flags().String("local-option", "default", "local option")
	group.AddCommand(leaf)
	root.AddCommand(group)
	var out bytes.Buffer
	if err := writeCLIInventory(&out, root); err != nil {
		t.Fatal(err)
	}
	var got []cliInventoryEntry
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[2].Path != "test-cli group leaf" || !got[2].Hidden ||
		!got[2].ArgsChecked || !got[2].Runnable || len(got[2].Aliases) != 1 {
		t.Fatalf("unexpected inventory: %+v", got)
	}
	flags := map[string]cliInventoryFlag{}
	for _, flag := range got[2].Flags {
		if _, exists := flags[flag.Name]; exists {
			t.Fatalf("duplicate flag %s", flag.Name)
		}
		flags[flag.Name] = flag
	}
	if !flags["global-option"].Inherited || flags["local-option"].Inherited ||
		flags["local-option"].Default != "default" || flags["help"].Type != "bool" {
		t.Fatalf("unexpected flag inventory: %+v", flags)
	}
}

func TestRegisteredCLIInventoryIncludesBlogroll(t *testing.T) {
	entries := cliCommandInventory(rootCmd)
	byPath := make(map[string]bool, len(entries))
	for i := range entries {
		entry := &entries[i]
		if byPath[entry.Path] {
			t.Fatalf("duplicate command path: %s", entry.Path)
		}
		byPath[entry.Path] = true
	}
	for _, name := range []string{"add", "list", "edit", "enable", "disable", "remove", "discover", "check", "import", "export", "update"} {
		if !byPath[rootCmd.Name()+" blogroll "+name] {
			t.Errorf("missing registered blogroll command %s", name)
		}
	}
}

// newCLIInventoryFixture builds a small, private command tree that mirrors the
// tricky parts of the real CLI: a root version, a root -v flag, persistent
// flags redeclared by a group, and a leaf local flag that shadows a root
// persistent flag. Each call returns the root of an independent tree.
func newCLIInventoryFixture() *cobra.Command {
	root := &cobra.Command{Use: "fixture", Short: "Fixture CLI", Version: "1.2.3"}
	root.PersistentFlags().BoolP("verbose", "v", false, "root verbose")
	root.PersistentFlags().String("mode", "root", "root mode")
	root.PersistentFlags().String("output", "root", "root output")
	group := &cobra.Command{Use: "group", Short: "Fixture group"}
	group.PersistentFlags().String("mode", "group", "group mode")
	leaf := &cobra.Command{Use: "leaf", Short: "Fixture leaf", Run: func(*cobra.Command, []string) {}}
	leaf.Flags().String("output", "leaf", "leaf output")
	bare := &cobra.Command{Use: "bare", Short: "Fixture with no own flags", Run: func(*cobra.Command, []string) {}}
	group.AddCommand(leaf)
	root.AddCommand(group, bare)
	return root
}

// cobraInventoryOracle computes what cobra itself reports for each command
// once it is executed: it adds --help and --version, then classifies flags
// with LocalFlags and InheritedFlags. These calls mutate the tree, so the
// oracle must run on its own copy of the fixture.
func cobraInventoryOracle(root *cobra.Command) map[string]cliInventoryEntry {
	expected := make(map[string]cliInventoryEntry)
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		cmd.InitDefaultHelpFlag()
		cmd.InitDefaultVersionFlag()
		entry := cliInventoryEntry{Path: cmd.CommandPath(), Usage: cmd.UseLine()}
		cmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
			entry.Flags = append(entry.Flags, newCLIInventoryFlag(flag, false))
		})
		cmd.InheritedFlags().VisitAll(func(flag *pflag.Flag) {
			entry.Flags = append(entry.Flags, newCLIInventoryFlag(flag, true))
		})
		expected[entry.Path] = entry
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(root)
	return expected
}

func cliInventoryFlagsByName(flags []cliInventoryFlag) map[string]cliInventoryFlag {
	byName := make(map[string]cliInventoryFlag, len(flags))
	for _, flag := range flags {
		byName[flag.Name] = flag
	}
	return byName
}

// TestCLIInventoryMatchesCobraWithoutMutation compares the inventory of one
// fixture tree with cobra's own flag classification of an identical second
// tree, and checks that the first tree is unchanged. It uses private trees so
// it does not depend on what other tests did to the shared rootCmd.
func TestCLIInventoryMatchesCobraWithoutMutation(t *testing.T) {
	root := newCLIInventoryFixture()
	before := commandTreeFlagNames(root)

	entries := cliCommandInventory(root)

	if after := commandTreeFlagNames(root); !reflect.DeepEqual(before, after) {
		t.Fatalf("inventory mutated the command tree:\nbefore %v\nafter  %v", before, after)
	}
	oracleRoot := newCLIInventoryFixture()
	expected := cobraInventoryOracle(oracleRoot)
	if len(entries) != len(expected) {
		t.Fatalf("inventory has %d commands, cobra has %d", len(entries), len(expected))
	}
	for i := range entries {
		got := &entries[i]
		want, ok := expected[got.Path]
		if !ok {
			t.Errorf("unexpected command %q", got.Path)
			continue
		}
		if got.Usage != want.Usage {
			t.Errorf("%s: usage %q, --help shows %q", got.Path, got.Usage, want.Usage)
		}
		gotFlags, wantFlags := cliInventoryFlagsByName(got.Flags), cliInventoryFlagsByName(want.Flags)
		if !reflect.DeepEqual(gotFlags, wantFlags) {
			t.Errorf("%s flags:\n got  %+v\n want %+v", got.Path, gotFlags, wantFlags)
		}
		if len(got.Flags) != len(gotFlags) {
			t.Errorf("%s: duplicate flag names in %+v", got.Path, got.Flags)
		}
	}
}

// TestCLIInventorySynthesizedFlagsAvoidTakenShorthands checks that the
// synthesized --help and --version flags drop a shorthand another flag owns.
func TestCLIInventorySynthesizedFlagsAvoidTakenShorthands(t *testing.T) {
	root := &cobra.Command{Use: "fixture", Version: "1.0.0", Run: func(*cobra.Command, []string) {}}
	root.Flags().StringP("host", "h", "", "host name")
	flags := cliInventoryFlagsByName(cliCommandFlags(root))
	if flags["help"].Shorthand != "" {
		t.Errorf("--help must not claim -h when --host owns it: %+v", flags["help"])
	}
	if flags["version"].Shorthand != "v" || flags["version"].Type != "bool" {
		t.Errorf("--version should be a bool with -v when -v is free: %+v", flags["version"])
	}
}

// TestCLIInventoryDoesNotMutateRegisteredCommandFlags also runs the
// inventory on the real command tree and checks it stays unchanged.
func TestCLIInventoryDoesNotMutateRegisteredCommandFlags(t *testing.T) {
	before := commandTreeFlagNames(rootCmd)
	if err := writeCLIInventory(io.Discard, rootCmd); err != nil {
		t.Fatal(err)
	}
	if after := commandTreeFlagNames(rootCmd); !reflect.DeepEqual(before, after) {
		t.Fatal("inventory must not mutate the registered command tree's flag sets")
	}
}

func commandTreeFlagNames(root *cobra.Command) map[string][]string {
	snapshot := make(map[string][]string)
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		names := make([]string, 0)
		cmd.Flags().VisitAll(func(flag *pflag.Flag) { names = append(names, "flag:"+flag.Name) })
		cmd.PersistentFlags().VisitAll(func(flag *pflag.Flag) { names = append(names, "persistent:"+flag.Name) })
		snapshot[cmd.CommandPath()] = names
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(root)
	return snapshot
}
