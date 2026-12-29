package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stubbedev/lys/agents/internal/client"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheCommandLine(t *testing.T) {
	for _, tc := range []struct {
		name           string
		args           []string
		fails          error
		status         appcli.Status
		stdout, stderr string
		ran            *client.Start
	}{
		{name: "the window", ran: &client.Start{}},
		{name: "waiting for one", args: []string{appcli.ServiceArg}, ran: &client.Start{Wait: true}},
		{name: "a new session", args: []string{appcli.NewArg}, ran: &client.Start{New: true}},
		{name: "a session", args: []string{client.SessionArg, "ab"}, ran: &client.Start{Session: "ab"}},
		{name: "a project", args: []string{"/work/../lys"}, ran: &client.Start{Folder: "/lys"}},
		{name: "help", args: []string{"--help"}, stdout: usage},
		{name: "the version", args: []string{"-V"}, stdout: "lys-agents dev\n"},
		{name: "a failure", fails: errors.New("agents: no compositor"), status: appcli.Failed, stderr: "lys-agents: agents: no compositor\n", ran: &client.Start{}},
		{name: "two projects", args: []string{"a", "b"}, status: appcli.Misused, stderr: "error: unexpected argument \"b\"\n"},
		{name: "a project and a new session", args: []string{appcli.NewArg, "a"}, status: appcli.Misused, stderr: "error: one folder or one option at a time\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			var ran *client.Start
			status := run(tc.args, &stdout, &stderr, func(s client.Start) error {
				ran = &s
				return tc.fails
			})
			if status != tc.status || stdout.String() != tc.stdout || !bytes.HasPrefix(stderr.Bytes(), []byte(tc.stderr)) || (tc.stderr == "") != (stderr.Len() == 0) {
				t.Errorf("status %d, stdout %q, stderr %q", status, stdout.String(), stderr.String())
			}
			if (ran == nil) != (tc.ran == nil) || ran != nil && *ran != *tc.ran {
				t.Errorf("ran %+v, want %+v", ran, tc.ran)
			}
		})
	}
}
