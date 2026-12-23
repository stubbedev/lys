// Package isolation tells a test binary lib/testhome isolated from one
// it did not: only the first may start programs or reach a session bus,
// since the second's are those of whoever runs the tests.
package isolation

import (
	"errors"
	"os"
	"runtime/debug"
	"strings"
)

// Env names the scratch home lib/testhome isolated the test binary in,
// and every process it starts inherits.
const Env = "LYS_TESTHOME"

// ErrUnisolated is a test binary that lib/testhome did not isolate
// reaching for the host session.
var ErrUnisolated = errors.New("a test binary lib/testhome did not isolate reaches for the host session; call testhome.Run from its TestMain")

// Check is ErrUnisolated in a test binary lib/testhome did not isolate,
// nil in any other process.
func Check() error {
	if os.Getenv(Env) == "" && inTest() {
		return ErrUnisolated
	}
	return nil
}

// testBinary ends the import path go test builds a package's tests as.
const testBinary = ".test"

// inTest reads what testing.Testing answers from the build information:
// importing package testing would link it, and its flags, into every
// program that starts another.
func inTest() bool {
	build, ok := debug.ReadBuildInfo()
	return ok && strings.HasSuffix(build.Path, testBinary)
}
