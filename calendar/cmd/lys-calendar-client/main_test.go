package main

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/internal/client"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheCommandLine(t *testing.T) {
	failing := errors.New("calendar: connect: no compositor")
	for _, tc := range []struct {
		name           string
		args           []string
		fails          error
		status         appcli.Status
		stdout, stderr string
		ran            []client.Mode
	}{
		{name: "a window", ran: []client.Mode{client.Window}},
		{name: "waiting for one", args: []string{appcli.ServiceArg}, ran: []client.Mode{client.Waiting}},
		{name: "help", args: []string{"--help"}, stdout: usage},
		{name: "the version", args: []string{"-V"}, stdout: "lys-calendar-client dev\n"},
		{name: "a failure", fails: failing, status: appcli.Failed, stderr: "lys-calendar-client: calendar: connect: no compositor\n", ran: []client.Mode{client.Window}},
		{name: "an argument it does not take", args: []string{"today"}, status: appcli.Misused, stderr: "error: unexpected argument \"today\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			var ran []client.Mode
			status := run(tc.args, &stdout, &stderr, func(mode client.Mode) error {
				ran = append(ran, mode)
				return tc.fails
			})
			if status != tc.status || stdout.String() != tc.stdout || !bytes.HasPrefix(stderr.Bytes(), []byte(tc.stderr)) || (tc.stderr == "") != (stderr.Len() == 0) || !slices.Equal(ran, tc.ran) {
				t.Errorf("status %d, ran %v, stdout %q, stderr %q", status, ran, stdout.String(), stderr.String())
			}
		})
	}
}
