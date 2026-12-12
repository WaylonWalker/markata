//go:build !windows

package workbench

import "os"

// killPublishGitTree force-stops a Git command. Git runs directly here, so
// killing its process stops the command that changes the checkout.
func killPublishGitTree(process *os.Process) error {
	return process.Kill()
}
