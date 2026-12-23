package testbuild

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const listTimeout = time.Minute

// Dependencies are the import paths of every package that pkg, an import
// path or a directory, links. env adds to the go command's environment,
// for a test that changed its own HOME.
func Dependencies(t *testing.T, pkg string, env ...string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	list := exec.CommandContext(ctx, "go", "list", "-deps", pkg) //nolint:gosec // a package the test names
	list.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	list.Stderr = &stderr
	out, err := list.Output()
	if err != nil {
		t.Fatalf("testbuild: go list -deps %s: %v: %s", pkg, err, stderr.Bytes())
	}
	return strings.Fields(string(out))
}
