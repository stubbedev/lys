package main

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheArgumentsAskForOneThing(t *testing.T) {
	for _, c := range []struct {
		args     []string
		want     command
		programs []string
		bad      bool
	}{
		{nil, serve, nil, false},
		{[]string{"--version"}, printVersion, nil, false},
		{[]string{"--help"}, printHelp, nil, false},
		{[]string{"-h"}, printHelp, nil, false},
		{[]string{"--programs", "/a/bin", "--programs=/b/bin"}, serve, []string{"/a/bin", "/b/bin"}, false},
		{[]string{"--programs"}, serve, nil, true},
		{[]string{"--config", "x"}, serve, nil, true},
		{[]string{"extra"}, serve, nil, true},
	} {
		if got, programs, err := parseArgs(c.args); got != c.want || !slices.Equal(programs, c.programs) || (err != nil) != c.bad {
			t.Errorf("%q: %v, %q, %v", c.args, got, programs, err)
		}
	}
}

func TestTheServiceEndsQuietlyWhileItConnects(t *testing.T) {
	dbusxtest.EndsWhileItConnects(t, func() error { return run(nil) })
}

func TestTheServiceEndsWithTheSessionBus(t *testing.T) {
	dbusxtest.EndsWithTheBus(t, accountsapi.ServiceAddress.Name, func() error { return run(nil) })
}
