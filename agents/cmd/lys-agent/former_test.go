package main

import (
	"io"
	"strings"
	"testing"
)

func TestACommandThatMovedNamesItsSuccessor(t *testing.T) {
	for args, want := range map[string]string{
		"sessions":             "`lysctl agent list`",
		"sessions --json":      "`lysctl agent list`",
		"sessions show 3kq":    "`lysctl agent show`",
		"sessions delete 3kq":  "`lysctl agent delete`",
		"models":               "`lysctl agent models`",
		"run -q hello":         "`lysctl agent run`",
		"frobnicate --quickly": `unknown command "frobnicate"`,
	} {
		status, err := invocation{stdout: io.Discard}.command(t.Context(), strings.Fields(args))
		if status != exitUsage || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %d, %v; want %s", args, status, err, want)
		}
	}
}
