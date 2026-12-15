package groups

import (
	"os/exec"
)

func execCommand(command string) *exec.Cmd {
	return exec.Command("sh", "-c", command) //nolint:gosec
}
