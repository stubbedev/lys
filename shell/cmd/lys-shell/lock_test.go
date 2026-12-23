package main

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/lib/dbustest"
)

func TestLockSaysTheSessionIsLockedOnlyWhenTheShellLocks(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"enabled", nil, "Session locked\n"},
		{"disabled", lockclient.ErrDisabled, "Error: lock failed: " + lockclient.ErrDisabled.Error() + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dbustest.Session(t)
			serveFakeShellLocking(t, tc.err)
			runSteps(t, []step{{[]string{"lock"}, tc.want}})
			if stdout, _, _ := runCaptured(t, false, "lock"); tc.err != nil && stdout != "" {
				t.Errorf("a refused lock printed %q", stdout)
			}
		})
	}
}
