package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/buildinfo"
)

func TestWhatTheArgumentsMean(t *testing.T) {
	failed := errors.New("no screen")
	for name, tc := range map[string]struct {
		args   []string
		client error
		shown  []start
		out    string
		code   int
		says   string
	}{
		"nothing":        {shown: []start{{}}, code: exitOK},
		"never asking":   {args: []string{"--approve-all"}, shown: []start{{approvals: agentsapi.ApproveAll}}, code: exitOK},
		"a session":      {args: []string{"--session", "ab1"}, shown: []start{{Session: "ab1"}}, code: exitOK},
		"in short":       {args: []string{"-s", "ab1"}, shown: []start{{Session: "ab1"}}, code: exitOK},
		"the last":       {args: []string{"-C"}, shown: []start{{Last: true}}, code: exitOK},
		"both of them":   {args: []string{"-C", "-s", "ab1"}, says: "exclude", code: exitUsage},
		"it fails":       {client: failed, says: failed.Error(), shown: []start{{}}, code: exitFailed},
		"in a pipe":      {client: errNoTerminal, says: errNoTerminal.Error(), shown: []start{{}}, code: exitUsage},
		"the version":    {args: []string{"--version"}, out: agentsapi.CLIProgram + " " + buildinfo.Version() + "\n", code: exitOK},
		"help":           {args: []string{"--help"}, out: usage, code: exitOK},
		"no such option": {args: []string{"--zzz"}, says: "zzz", code: exitUsage},
	} {
		var out strings.Builder
		var shown []start
		at := invocation{stdout: &out, terminal: func(_ context.Context, start start) error {
			shown = append(shown, start)
			return tc.client
		}}
		code, err := at.command(t.Context(), tc.args)
		if code != tc.code || (err == nil) != (tc.says == "") || err != nil && !strings.Contains(err.Error(), tc.says) || out.String() != tc.out || !slices.Equal(shown, tc.shown) {
			t.Errorf("%s: %d, %v, printed %q and showed the client %+v", name, code, err, out.String(), shown)
		}
	}
}
