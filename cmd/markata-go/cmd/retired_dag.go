package cmd

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"

	"github.com/spf13/cobra"
)

// The experimental serial DAG executor was retired in v0.17.0. Its opt-ins stay
// accepted so existing scripts, Helm values and Builder Admin deployments keep
// working: each one is a no-op that prints one deprecation warning per process.
const (
	dagBuildEnv        = "MARKATA_GO_DAG"
	retiredDAGFlag     = "dag"
	retiredDAGVersion  = "v0.17.0"
	retiredDAGFlagHelp = "deprecated no-op: the DAG executor was retired in " + retiredDAGVersion + "; builds always use the normal executor"
)

var (
	// retiredDAGValue receives every --dag value. Nothing reads it: the flag
	// exists only so that old command lines still parse.
	retiredDAGValue bool
	// retiredDAGWarned limits the deprecation warning to one per process, so
	// serve rebuilds and repeated in-process builds do not repeat it.
	retiredDAGWarned atomic.Bool
)

func init() {
	for _, command := range []*cobra.Command{buildCmd, serveCmd, builderAdminCmd} {
		command.Flags().BoolVar(&retiredDAGValue, retiredDAGFlag, false, retiredDAGFlagHelp)
		// --help skips PersistentPreRunE, so warn from the help path too.
		command.SetHelpFunc(func(cmd *cobra.Command, args []string) {
			warnRetiredDAGOptIn(cmd)
			if parent := cmd.Parent(); parent != nil {
				parent.HelpFunc()(cmd, args)
				return
			}
			renderCommandHelp(cmd)
		})
	}
}

// retiredDAGOptIns lists the retired DAG opt-ins present for cmd: an explicit
// --dag flag (any value) and a nonempty MARKATA_GO_DAG (any value, valid or not).
func retiredDAGOptIns(cmd *cobra.Command) []string {
	var optIns []string
	if cmd != nil {
		if flag := cmd.Flags().Lookup(retiredDAGFlag); flag != nil && flag.Changed {
			optIns = append(optIns, "--"+retiredDAGFlag)
		}
	}
	if strings.TrimSpace(os.Getenv(dagBuildEnv)) != "" {
		optIns = append(optIns, dagBuildEnv)
	}
	return optIns
}

// warnRetiredDAGOptIn prints the deprecation warning to stderr when cmd uses a
// retired DAG opt-in. It never fails and never changes the build.
func warnRetiredDAGOptIn(cmd *cobra.Command) {
	optIns := retiredDAGOptIns(cmd)
	if len(optIns) == 0 || !retiredDAGWarned.CompareAndSwap(false, true) {
		return
	}
	writer := errWriter()
	if cmd != nil {
		writer = cmd.ErrOrStderr()
	}
	_, _ = fmt.Fprintln(writer, retiredDAGWarning(optIns))
}

func retiredDAGWarning(optIns []string) string {
	subject, status, object, removal := optIns[0], "is deprecated and has", "it", "it"
	if len(optIns) > 1 {
		subject, status, object, removal = strings.Join(optIns, " and "), "are deprecated and have", "them", "they"
	}
	return fmt.Sprintf(
		"Warning: %s %s no effect. The DAG build executor was retired in %s, so markata-go uses the normal build executor. Remove %s; %s will be removed in a future release.",
		subject, status, retiredDAGVersion, object, removal,
	)
}
