package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/notes/internal/client"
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
		{name: "a new note", args: []string{appcli.NewArg}, ran: &client.Start{New: true}},
		{name: "a new note in a small window", args: []string{client.SmallArg}, ran: &client.Start{Small: true}},
		{name: "a note", args: []string{"work/plan.md"}, ran: &client.Start{Note: "work/plan.md"}},
		{name: "a link to a note", args: []string{"lys:note/work/a%20plan.md"}, ran: &client.Start{Note: "work/a plan.md"}},
		{name: "a link to a block of a note", args: []string{"lys:note/plan.md#Ask%20Ana"}, ran: &client.Start{Note: "plan.md", At: "Ask Ana"}},
		{name: "a link to something else", args: []string{"lys:event/1"}, status: appcli.Misused, stderr: "error: \"lys:event/1\" links to no note\n"},
		{name: "a broken link", args: []string{"lys:note"}, status: appcli.Misused, stderr: "error: \"lys:note\": not a lys: link\n"},
		{name: "help", args: []string{"--help"}, stdout: usage},
		{name: "the version", args: []string{"-V"}, stdout: "lys-notes-client dev\n"},
		{name: "a failure", fails: errors.New("notes: no compositor"), status: appcli.Failed, stderr: "lys-notes-client: notes: no compositor\n", ran: &client.Start{}},
		{name: "two notes", args: []string{"a.md", "b.md"}, status: appcli.Misused, stderr: "error: unexpected argument \"b.md\"\n"},
		{name: "a note and a new one", args: []string{appcli.NewArg, "a.md"}, status: appcli.Misused, stderr: "error: one note or one option at a time\n"},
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
