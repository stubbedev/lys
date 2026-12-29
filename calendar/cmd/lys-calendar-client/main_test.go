package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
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
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		args           []string
		fails          error
		status         appcli.Status
		stdout, stderr string
		ran            []client.Mode
		opened         []string
	}{
		{name: "a window", ran: []client.Mode{client.Window}},
		{name: "waiting for one", args: []string{appcli.ServiceArg}, ran: []client.Mode{client.Waiting}},
		{name: "help", args: []string{"--help"}, stdout: usage},
		{name: "the version", args: []string{"-V"}, stdout: "lys-calendar-client dev\n"},
		{name: "a failure", fails: failing, status: appcli.Failed, stderr: "lys-calendar-client: calendar: connect: no compositor\n", ran: []client.Mode{client.Window}},
		{name: "calendars to open", args: []string{"a.ics", "/b.ics", "webcal://example.org/c"}, ran: []client.Mode{client.Window}, opened: []string{filepath.Join(here, "a.ics"), "/b.ics", "webcal://example.org/c"}},
		{name: "links to open", args: []string{"lys:todo/a", "lys:event/b%40c"}, ran: []client.Mode{client.Window}, opened: []string{"lys:todo/a", "lys:event/b%40c"}},
		{name: "a page to open", args: []string{"https://example.org/"}, status: appcli.Misused, stderr: "error: \"https://example.org/\" is not a local file\n"},
		{name: "a file for no window", args: []string{appcli.ServiceArg, "a.ics"}, status: appcli.Misused, stderr: "error: unexpected argument \"a.ics\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			var ran []client.Mode
			var open []string
			status := run(tc.args, &stdout, &stderr, func(mode client.Mode, files []string) error {
				ran, open = append(ran, mode), files
				return tc.fails
			})
			if status != tc.status || stdout.String() != tc.stdout || !bytes.HasPrefix(stderr.Bytes(), []byte(tc.stderr)) || (tc.stderr == "") != (stderr.Len() == 0) || !slices.Equal(ran, tc.ran) || !slices.Equal(open, tc.opened) {
				t.Errorf("status %d, ran %v with %q, stdout %q, stderr %q", status, ran, open, stdout.String(), stderr.String())
			}
		})
	}
}
