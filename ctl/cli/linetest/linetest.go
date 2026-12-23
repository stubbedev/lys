// Package linetest holds a command line that another component writes, into
// a config or a menu, to what lysctl takes.
package linetest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/ops"
)

const program = "lysctl"

// Check is why lysctl refuses line, nil when it takes it. Nothing runs.
func Check(line string) error {
	words := strings.Fields(line)
	if len(words) < 3 || words[0] != program {
		return fmt.Errorf("%q does not name an operation of %s", line, program)
	}
	return cli.Check(cli.Program{Name: program, Nouns: ops.Nouns(dial.New())}, words[1:])
}

// Require fails the test for each of the lines of lysctl that it refuses, and
// when none is one of lysctl's. Other programs' lines are passed over.
func Require(t testing.TB, lines []string) {
	t.Helper()
	checked := 0
	for _, line := range lines {
		if !strings.HasPrefix(line, program+" ") {
			continue
		}
		checked++
		if err := Check(line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
	if checked == 0 {
		t.Errorf("none of the %d lines is one of %s", len(lines), program)
	}
}
