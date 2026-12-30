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
		shown  []agentsapi.Approvals
		out    string
		code   int
		says   string
	}{
		"nothing":        {shown: []agentsapi.Approvals{""}, code: exitOK},
		"never asking":   {args: []string{"--approve-all"}, shown: []agentsapi.Approvals{agentsapi.ApproveAll}, code: exitOK},
		"it fails":       {client: failed, says: failed.Error(), shown: []agentsapi.Approvals{""}, code: exitFailed},
		"in a pipe":      {client: errNoTerminal, says: errNoTerminal.Error(), shown: []agentsapi.Approvals{""}, code: exitUsage},
		"the version":    {args: []string{"--version"}, out: agentsapi.CLIProgram + " " + buildinfo.Version() + "\n", code: exitOK},
		"help":           {args: []string{"--help"}, out: usage, code: exitOK},
		"no such option": {args: []string{"--zzz"}, says: "zzz", code: exitUsage},
	} {
		var out strings.Builder
		var shown []agentsapi.Approvals
		at := invocation{stdout: &out, terminal: func(_ context.Context, approvals agentsapi.Approvals) error {
			shown = append(shown, approvals)
			return tc.client
		}}
		code, err := at.command(t.Context(), tc.args)
		if code != tc.code || (err == nil) != (tc.says == "") || err != nil && !strings.Contains(err.Error(), tc.says) || out.String() != tc.out || !slices.Equal(shown, tc.shown) {
			t.Errorf("%s: %d, %v, printed %q and showed the client %q", name, code, err, out.String(), shown)
		}
	}
}
