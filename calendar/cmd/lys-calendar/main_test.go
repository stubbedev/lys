package main

import (
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheArgumentsAskForOneThing(t *testing.T) {
	for _, c := range []struct {
		args []string
		want command
		path string
		bad  bool
	}{
		{nil, serve, "", false},
		{[]string{"--version"}, printVersion, "", false},
		{[]string{"-h"}, printHelp, "", false},
		{[]string{"--store", "/a/b.db"}, serve, "/a/b.db", false},
		{[]string{"--store"}, serve, "", true},
		{[]string{"--config", "x"}, serve, "", true},
		{[]string{"extra"}, serve, "", true},
	} {
		if got, path, err := parseArgs(c.args); got != c.want || path != c.path || (err != nil) != c.bad {
			t.Errorf("%q: %v, %q, %v", c.args, got, path, err)
		}
	}
}

func TestTheServiceEndsQuietlyWhileItConnects(t *testing.T) {
	dbusxtest.EndsWhileItConnects(t, func() error { return run(filepath.Join(t.TempDir(), "calendar.db")) })
}

func TestTheServiceEndsWithTheSessionBus(t *testing.T) {
	dbusxtest.EndsWithTheBus(t, calendarapi.ServiceAddress.Name, func() error { return run(filepath.Join(t.TempDir(), "calendar.db")) })
}
