package cli

import (
	"os/exec"
)

func runGitDir(dir string, args ...string) error {
	all := append([]string{"-C", dir}, args...)
	cmd := exec.Command("git", all...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run()
}
