package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/contacts/internal/client"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheCommandLine(t *testing.T) {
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
		ran            *client.Start
	}{
		{name: "the window", ran: &client.Start{}},
		{name: "waiting for one", args: []string{appcli.ServiceArg}, ran: &client.Start{Wait: true}},
		{name: "a new contact", args: []string{appcli.NewArg}, ran: &client.Start{New: true}},
		{name: "contacts to bring in", args: []string{"a.vcf", "/b.vcf"}, ran: &client.Start{Files: []string{filepath.Join(here, "a.vcf"), "/b.vcf"}}},
		{name: "a link to a person", args: []string{"lys:contact/b7/a%3A1"}, ran: &client.Start{Person: "b7/a:1"}},
		{name: "a link to something else", args: []string{"lys:note/a.md"}, status: appcli.Misused, stderr: "error: \"lys:note/a.md\" links to no contact\n"},
		{name: "a broken link", args: []string{"lys:contact"}, status: appcli.Misused, stderr: "error: \"lys:contact\": not a lys: link\n"},
		{name: "a link for a new contact", args: []string{appcli.NewArg, "lys:contact/1"}, status: appcli.Misused, stderr: "error: unexpected argument \"lys:contact/1\"\n"},
		{name: "help", args: []string{"--help"}, stdout: usage},
		{name: "the version", args: []string{"-V"}, stdout: "lys-contacts-client dev\n"},
		{name: "a failure", fails: errors.New("contacts: no compositor"), status: appcli.Failed, stderr: "lys-contacts-client: contacts: no compositor\n", ran: &client.Start{}},
		{name: "a page to open", args: []string{"https://example.org/"}, status: appcli.Misused, stderr: "error: \"https://example.org/\" is not a local file\n"},
		{name: "a file for a new contact", args: []string{appcli.NewArg, "a.vcf"}, status: appcli.Misused, stderr: "error: unexpected argument \"a.vcf\"\n"},
		{name: "waiting for a new contact", args: []string{appcli.NewArg, appcli.ServiceArg}, status: appcli.Misused, stderr: "error: one option at a time\n"},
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
			if (ran == nil) != (tc.ran == nil) || ran != nil && (ran.Wait != tc.ran.Wait || ran.New != tc.ran.New || ran.Person != tc.ran.Person || !slices.Equal(ran.Files, tc.ran.Files)) {
				t.Errorf("ran %+v, want %+v", ran, tc.ran)
			}
		})
	}
}
