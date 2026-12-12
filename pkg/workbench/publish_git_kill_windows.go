//go:build windows

package workbench

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// killPublishGitTree force-stops a Git command and every process it started.
// On Windows git.exe is often a launcher for the real Git, so killing only the
// launcher would leave the real Git changing the checkout.
func killPublishGitTree(process *os.Process) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// #nosec G204 -- fixed command; the PID belongs to a Git process this server started.
	if err := exec.CommandContext(ctx, "taskkill", "/T", "/F", "/PID", strconv.Itoa(process.Pid)).Run(); err != nil {
		return process.Kill()
	}
	return nil
}
