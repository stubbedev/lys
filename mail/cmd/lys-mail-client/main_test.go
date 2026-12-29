package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/mail/internal/client"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type ran struct {
	mode client.Mode
	uri  string
}

func runCaptured(t *testing.T, args ...string) (stdout, stderr string, code appcli.Status, runs []ran) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut, func(mode client.Mode, uri string) error {
		runs = append(runs, ran{mode: mode, uri: uri})
		return nil
	})
	return out.String(), errOut.String(), code, runs
}

func TestHelpAndVersionShowNothing(t *testing.T) {
	for _, tc := range []struct{ arg, want string }{
		{"-h", usage}, {"--help", usage}, {"--version", "lys-mail-client dev\n"}, {"-V", "lys-mail-client dev\n"},
	} {
		stdout, stderr, code, runs := runCaptured(t, tc.arg)
		if code != appcli.OK || stderr != "" || stdout != tc.want || runs != nil {
			t.Errorf("lys-mail-client %s: code %d stderr %q stdout %q runs %v", tc.arg, code, stderr, stdout, runs)
		}
	}
}

func TestWhatTheCommandDoesNotTakeIsAUsageError(t *testing.T) {
	for _, args := range [][]string{{"--bogus"}, {"inbox"}, {appcli.ServiceArg, "x"}, {appcli.ServiceArg, "mailto:a@b"}, {"mailto:not an address"}, {"mailto:a@b", "mailto:c@d"}, {"lys:note/a.md"}, {"lys:message/work"}} {
		stdout, stderr, code, runs := runCaptured(t, args...)
		if code != appcli.Misused || stdout != "" || !strings.HasPrefix(stderr, "error: ") || runs != nil {
			t.Errorf("lys-mail-client %q: code %d stdout %q stderr %q runs %v", args, code, stdout, stderr, runs)
		}
	}
}

func TestTheServiceWaitsAndAWindowOpensOtherwise(t *testing.T) {
	if _, _, code, runs := runCaptured(t, appcli.ServiceArg); code != appcli.OK || len(runs) != 1 || runs[0] != (ran{mode: client.Service}) {
		t.Errorf("--service: code %d ran %v", code, runs)
	}
	if _, _, code, runs := runCaptured(t); code != appcli.OK || len(runs) != 1 || runs[0] != (ran{mode: client.Window}) {
		t.Errorf("no argument: code %d ran %v", code, runs)
	}
	for _, uri := range []string{"mailto:ada@example.org?subject=Hi", "lys:message/work/a@x"} {
		if _, _, code, runs := runCaptured(t, uri); code != appcli.OK || len(runs) != 1 || runs[0] != (ran{mode: client.Window, uri: uri}) {
			t.Errorf("%s: code %d ran %v", uri, code, runs)
		}
	}
}

func TestAClientThatFailsSaysWhy(t *testing.T) {
	var errOut bytes.Buffer
	code := run(nil, &bytes.Buffer{}, &errOut, func(client.Mode, string) error { return errors.New("mail: connect: no compositor") })
	if code != appcli.Failed || errOut.String() != "lys-mail-client: mail: connect: no compositor\n" {
		t.Errorf("code %d stderr %q", code, errOut.String())
	}
}
