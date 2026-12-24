// Package linetest holds a command line that another component writes, into
// a config or a menu, to what lysctl takes.
package linetest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/desktop/shlex"
)

// Check is why lysctl refuses line, nil when it takes it. Nothing runs.
func Check(line string) error {
	words, ok := shlex.Split(line)
	if !ok {
		return fmt.Errorf("%q has a quote without its end", line)
	}
	if len(words) < 2 || words[0] != identity.Name || len(words) == 2 && !strings.HasPrefix(words[1], "-") {
		return fmt.Errorf("%q does not name an operation of %s", line, identity.Name)
	}
	return cli.Check(cli.Program{Name: identity.Name, Summary: identity.Summary, Nouns: ops.Nouns(dial.New())}, words[1:])
}

// Lines is the commands of lysctl in a piece of shell, or in a config that
// holds some, each without what follows it: a pipe, a redirection or the next
// command.
func Lines(shell string) []string {
	shell = strings.ReplaceAll(shell, "\\\n", " ")
	var lines []string
	for {
		_, from, found := strings.Cut(shell, identity.Name+" ")
		if !found {
			return lines
		}
		end := commandEnd(from)
		lines = append(lines, strings.TrimSpace(identity.Name+" "+from[:end]))
		shell = from[end:]
	}
}

// commandEnd is where the command that shell begins with ends.
func commandEnd(shell string) int {
	var quote rune
	for i, r := range shell {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case strings.ContainsRune("|&;<>()\n", r):
			return i
		}
	}
	return len(shell)
}

// Require fails the test for each of the lines of lysctl that it refuses, and
// when none is one of lysctl's. Other programs' lines are passed over.
func Require(t testing.TB, lines []string) {
	t.Helper()
	checked := 0
	for _, line := range lines {
		if !strings.HasPrefix(line, identity.Name+" ") {
			continue
		}
		checked++
		if err := Check(line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
	if checked == 0 {
		t.Errorf("none of the %d lines is one of %s", len(lines), identity.Name)
	}
}
