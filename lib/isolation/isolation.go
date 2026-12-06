// Package isolation tells a test binary lib/testhome isolated from one
// it did not: only the first may start programs or reach a session bus,
// since the second's are those of whoever runs the tests.
package isolation

import (
	"errors"
	"os"
	"testing"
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
	if testing.Testing() && os.Getenv(Env) == "" {
		return ErrUnisolated
	}
	return nil
}
