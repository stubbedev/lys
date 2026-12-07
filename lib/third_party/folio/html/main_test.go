package html

import (
	"fmt"
	"os"
	"testing"
)

// TestMain points the system font search at an empty home before any
// look-up, so text falls back to the bundled faces and a page draws the
// same on every machine, as its golden needs.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "folio-html-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, k := range []string{"HOME", "XDG_DATA_HOME"} {
		if err := os.Setenv(k, home); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	code := m.Run()
	if err := os.RemoveAll(home); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}
