package main

import (
	"testing"

	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheArgumentsAskForOneThing(t *testing.T) {
	for _, c := range []struct {
		args []string
		want command
		bad  bool
	}{
		{nil, serve, false},
		{[]string{"--version"}, printVersion, false},
		{[]string{"--help"}, printHelp, false},
		{[]string{"-h"}, printHelp, false},
		{[]string{"--config", "x"}, serve, true},
		{[]string{"extra"}, serve, true},
	} {
		if got, err := parseArgs(c.args); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %v, %v", c.args, got, err)
		}
	}
}
