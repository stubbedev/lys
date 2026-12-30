package access

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	ctl "github.com/stubbedev/lys/ctl/identity"
	shell "github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/buspeer"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/mail/mailapi"
	mcp "github.com/stubbedev/lys/mcp/identity"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type peers map[string]buspeer.Program

func (p peers) Identify(sender string) buspeer.Peer { return buspeer.Peer{Program: p[sender]} }
func (p peers) Forget(sender string)                { delete(p, sender) }

func install(t *testing.T, path string) buspeer.Program {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return buspeer.Program(path)
}

func link(t *testing.T, to, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Symlink(to, path); err != nil {
		t.Fatal(err)
	}
}

func directory(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func programs(t *testing.T, p peers, log func(error), directories ...string) *Programs {
	t.Helper()
	got, err := New(p, directories, log)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestEachProgramMayDoWhatItIsForAndNoOtherAnything(t *testing.T) {
	root := directory(t)
	bin, store, elsewhere := filepath.Join(root, "bin"), filepath.Join(root, "store"), filepath.Join(root, "elsewhere")
	mail, ctl := install(t, filepath.Join(bin, mailapi.Program)), install(t, filepath.Join(bin, ctl.Name))
	contacts := install(t, filepath.Join(bin, contactsapi.Program))
	calendar := install(t, filepath.Join(bin, calendarapi.Program))
	install(t, filepath.Join(bin, shell.Name))
	settings := install(t, filepath.Join(store, settingspage.Program))
	link(t, string(settings), filepath.Join(bin, settingspage.Program))
	link(t, string(install(t, filepath.Join(store, "python3"))), filepath.Join(bin, mcp.Name))
	for name, c := range map[string]struct {
		program                   buspeer.Program
		mail, calendars, contacts bool
		manages                   bool
	}{
		"mail":                                 {program: mail, mail: true},
		"mail, replaced while it runs":         {program: mail + " (deleted)", mail: true},
		"mail, wrapped":                        {program: buspeer.Program(wrapped(filepath.Join(bin, mailapi.Program))), mail: true},
		"the calendar":                         {program: calendar, calendars: true},
		"the contacts":                         {program: contacts, contacts: true},
		"the command line":                     {program: ctl, manages: true},
		"settings, through a link":             {program: settings, manages: true},
		"settings, wrapped, through a link":    {program: buspeer.Program(wrapped(filepath.Join(store, settingspage.Program))), manages: true},
		"a program of lys without a use":       {program: buspeer.Program(filepath.Join(bin, shell.Name))},
		"what a link of another name leads to": {program: buspeer.Program(filepath.Join(store, "python3"))},
		"the same name elsewhere":              {program: install(t, filepath.Join(elsewhere, mailapi.Program))},
		"the same name, wrapped, elsewhere":    {program: buspeer.Program(wrapped(filepath.Join(elsewhere, mailapi.Program)))},
		"a stranger":                           {program: "/usr/bin/python3"},
		"a Flatpak":                            {program: "flatpak:org.example.Mail"},
		"a Flatpak that takes a name":          {program: "flatpak:" + mailapi.Program},
		"one that cannot be identified":        {},
	} {
		t.Run(name, func(t *testing.T) {
			var logged []error
			p := programs(t, peers{":1.7": c.program}, func(err error) { logged = append(logged, err) }, bin)
			refusals := 0
			for what, got := range map[string]struct {
				err  error
				want bool
			}{
				"mail":      {p.Runs(":1.7", accountsapi.ServiceMail), c.mail},
				"calendars": {p.Runs(":1.7", accountsapi.ServiceCalendar), c.calendars},
				"todos":     {p.Runs(":1.7", accountsapi.ServiceTodos), c.calendars},
				"contacts":  {p.Runs(":1.7", accountsapi.ServiceContacts), c.contacts},
				"changes":   {p.Manages(":1.7"), c.manages},
			} {
				if (got.err == nil) != got.want {
					t.Errorf("%s: %v, want allowed %v", what, got.err, got.want)
				}
				if got.err == nil {
					continue
				}
				refusals++
				if !errors.Is(got.err, accountsapi.ErrRefused) || !strings.Contains(got.err.Error(), string(c.program)) {
					t.Errorf("%s: the refusal %v", what, got.err)
				}
			}
			if refusals == 0 || len(logged) != 1 {
				t.Errorf("%d refusals logged as %v, want one line", refusals, logged)
			}
		})
	}
}

func TestAnUpdateIsFollowedAndTheProgramFromBeforeItRunsOn(t *testing.T) {
	root := directory(t)
	bin := filepath.Join(root, "bin")
	old, next := install(t, filepath.Join(root, "1", mailapi.Program)), install(t, filepath.Join(root, "2", mailapi.Program))
	link(t, string(old), filepath.Join(bin, mailapi.Program))
	p := programs(t, peers{"old": old, "next": next}, func(error) {}, bin)
	if err := p.Runs("next", accountsapi.ServiceMail); !errors.Is(err, accountsapi.ErrRefused) || !strings.Contains(err.Error(), "updated") {
		t.Errorf("a version that is not installed: %v", err)
	}
	link(t, string(next), filepath.Join(bin, mailapi.Program))
	for _, sender := range []string{"next", "old"} {
		if err := p.Runs(sender, accountsapi.ServiceMail); err != nil {
			t.Errorf("%s: %v", sender, err)
		}
	}
}

func TestAProgramIsLookedUpAgainWhenItCouldNotBeIdentified(t *testing.T) {
	bin := directory(t)
	mail := install(t, filepath.Join(bin, mailapi.Program))
	who := peers{}
	p := programs(t, who, func(error) {}, bin)
	if err := p.Runs(":1.7", accountsapi.ServiceMail); !errors.Is(err, accountsapi.ErrRefused) {
		t.Errorf("one that cannot be identified: %v", err)
	}
	who[":1.7"] = mail
	if err := p.Runs(":1.7", accountsapi.ServiceMail); err != nil {
		t.Error(err)
	}
	p.Left(":1.7")
	if _, known := who[":1.7"]; known {
		t.Error("a program that left is still known")
	}
}

// departed is the bus after everybody left it.
type departed struct{ peers }

func (departed) Identify(string) buspeer.Peer { return buspeer.Peer{Left: true} }

func TestAProgramThatLeftIsRefusedWithoutALine(t *testing.T) {
	p, err := New(departed{}, []string{directory(t)}, func(err error) { t.Errorf("logged %v", err) })
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Runs(":1.7", accountsapi.ServiceMail); !errors.Is(err, accountsapi.ErrRefused) {
		t.Errorf("acts for mail: %v", err)
	}
	if err := p.Manages(":1.7"); !errors.Is(err, accountsapi.ErrRefused) {
		t.Errorf("changes accounts: %v", err)
	}
}

func TestAWrappedProgramIsWhereNixpkgsMovesIt(t *testing.T) {
	if got := wrapped("/nix/store/x/bin/lys"); got != "/nix/store/x/bin/.lys-wrapped" {
		t.Errorf("wrapped is %q", got)
	}
}

func TestADirectoryIsAFullPath(t *testing.T) {
	if _, err := New(peers{}, []string{"bin"}, func(error) {}); err == nil {
		t.Error("a relative directory was taken")
	}
}
