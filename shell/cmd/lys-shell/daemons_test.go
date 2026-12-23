package main

import (
	"strings"
	"testing"
)

type step struct {
	args []string
	want string
}

// runSteps runs each command and checks stdout (code 0) or, for a
// want starting with "Error: ", stderr (code 1).
func runSteps(t *testing.T, steps []step) {
	t.Helper()
	for _, s := range steps {
		stdout, stderr, code := runCaptured(t, false, s.args...)
		got, wantCode := stdout, 0
		if strings.HasPrefix(s.want, "Error: ") {
			got, wantCode = stderr, 1
		}
		if code != wantCode || got != s.want {
			t.Errorf("%v: code %d stdout %q stderr %q\nwant %q", s.args, code, stdout, stderr, s.want)
		}
	}
}
