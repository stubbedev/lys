// Package actiontest checks which actions a command runs, on a fake that
// records them.
package actiontest

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
)

// Recorder keeps the actions it is asked to run.
type Recorder struct {
	Actions []string
	Failure error
}

// Dispatch keeps the actions, unless there is a Failure.
func (r *Recorder) Dispatch(_ context.Context, actions ...string) error {
	if r.Failure != nil {
		return r.Failure
	}
	r.Actions = append(r.Actions, actions...)
	return nil
}

// Case is a command line and the action it runs.
type Case struct {
	Args []string
	Want string
}

// Check runs each case on a noun of its own, which start makes with the
// recorder behind it, and requires that the command runs its action alone
// and prints nothing.
func Check(t *testing.T, start func() (op.Noun, *Recorder), cases []Case) {
	t.Helper()
	for _, tc := range cases {
		noun, recorder := start()
		got := clitest.Run(noun, append([]string{noun.Name}, tc.Args...)...)
		if (got != clitest.Outcome{}) || !slices.Equal(recorder.Actions, []string{tc.Want}) {
			t.Errorf("%s %s: got %+v and ran %q, want %q", noun.Name, strings.Join(tc.Args, " "), got, recorder.Actions, tc.Want)
		}
	}
}

// CheckMisused requires that each command line is refused as misused and
// runs nothing.
func CheckMisused(t *testing.T, start func() (op.Noun, *Recorder), lines [][]string) {
	t.Helper()
	for _, args := range lines {
		noun, recorder := start()
		got := clitest.Run(noun, append([]string{noun.Name}, args...)...)
		if got.Status != int(op.Misused) || len(recorder.Actions) != 0 {
			t.Errorf("%s %s: got %+v and ran %q, want status %d and no action", noun.Name, strings.Join(args, " "), got, recorder.Actions, op.Misused)
		}
	}
}
