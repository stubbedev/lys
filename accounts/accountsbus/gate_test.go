package accountsbus_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/accountstest"
	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/accounts/internal/access"
	"github.com/stubbedev/lys/lib/buspeer"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
)

const asClient = "LYS_ACCOUNTS_TEST_CLIENT"

func TestMain(m *testing.M) {
	if os.Getenv(asClient) != "" {
		askForThePassword()
	}
	testhome.Run(m)
}

// askForThePassword is a program that wants the password of the test's
// account, and writes what it is told.
func askForThePassword() {
	ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
	defer cancel()
	conn, err := dbusx.DialSession(ctx, 5*time.Second)
	if err != nil {
		_, _ = io.WriteString(os.Stdout, "dial: "+err.Error())
		os.Exit(1)
	}
	password, err := accountsapi.NewClient(conn).Password(ctx, "own", accountsapi.IMAP)
	if err != nil {
		password = []byte(err.Error())
	}
	_, _ = os.Stdout.Write(password)
	os.Exit(0)
}

func (f *fixture) guard(t *testing.T, directory string) {
	t.Helper()
	log := func(err error) { _, _ = f.Logs.Write([]byte(err.Error() + "\n")) }
	gate, err := access.New(buspeer.New(buspeer.FromBus(f.Bus.Conn(t)), kernfs.Proc, log), []string{directory}, log)
	if err != nil {
		t.Fatal(err)
	}
	f.Gate = gate
}

// installed is this test under another path.
func installed(t *testing.T, path string) string {
	t.Helper()
	self, err := os.Open(kernfs.SelfExecutable)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = self.Close() }()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, self); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAPasswordIsForTheProgramThatRunsTheServiceAlone(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	mail := installed(t, filepath.Join(bin, mailapi.Program))
	f := prepare(t)
	f.guard(t, bin)
	accountstest.Write(t, f.Store.File, signingIn)
	f.Serve(t)
	if err := credential.SetPassword(t.Context(), f.Keyring, "own", "", []byte("hunter2")); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		program string
		allowed bool
	}{
		"Mail":                               {mail, true},
		"Mail, wrapped":                      {installed(t, filepath.Join(bin, "."+mailapi.Program+"-wrapped")), true},
		"the same name in another directory": {installed(t, filepath.Join(root, "elsewhere", mailapi.Program)), false},
		"another program in the same one":    {installed(t, filepath.Join(bin, "stranger")), false},
	} {
		cmd := exec.CommandContext(t.Context(), c.program)
		cmd.Env = append(os.Environ(), asClient+"=1", dbusx.SessionBusEnv+"="+f.Bus.Address)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v: %s", name, err, out)
		}
		if got := string(out); (got == "hunter2") != c.allowed || !c.allowed && !strings.Contains(got, c.program+" may not") {
			t.Errorf("%s was told %q, want the password %v", name, got, c.allowed)
		}
	}
	if logs := f.Logs.String(); strings.Contains(logs, "hunter2") || strings.Count(logs, "stranger may not") != 1 {
		t.Errorf("logged %q", logs)
	}
}

func TestAStrangerSeesTheAccountsAndNothingElse(t *testing.T) {
	f := prepare(t)
	f.guard(t, t.TempDir())
	accountstest.Write(t, f.Store.File, signingIn)
	f.Serve(t)
	if err := credential.SetPassword(t.Context(), f.Keyring, "own", "", []byte("hunter2")); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	all, err := f.client.Accounts(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("%d accounts, %v", len(all), err)
	}
	if _, err := f.client.Status(ctx); err != nil {
		t.Error(err)
	}
	if err := f.client.Report(ctx, accountsapi.Status{Account: "ada", Service: accountsapi.ServiceMail, State: accountsapi.StateSignIn}); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return strings.Contains(f.Logs.String(), "act for the mail") }, "the report refused")
	if st := f.state(t, "ada", accountsapi.ServiceMail); st.State != accountsapi.StateOffline {
		t.Errorf("a stranger reported %+v", st)
	}
	for what, ask := range map[string]func() error{
		"Password":       func() error { _, err := f.client.Password(ctx, "own", accountsapi.IMAP); return err },
		"Token":          func() error { _, err := f.client.Token(ctx, "ada", accountsapi.ServiceMail); return err },
		"RefreshToken":   func() error { _, err := f.client.RefreshToken(ctx, "ada", accountsapi.ServiceMail, "x"); return err },
		"Save":           func() error { return f.client.Save(ctx, all[1], nil) },
		"Sync":           func() error { return f.client.Sync(ctx, "ada") },
		"Remove":         func() error { return f.client.Remove(ctx, "own") },
		"SetPassword":    func() error { return f.client.SetPassword(ctx, "own", "", []byte("x")) },
		"SignIn":         func() error { _, err := f.client.SignIn(ctx, "ada"); return err },
		"SetOAuthClient": func() error { return f.client.SetOAuthClient(ctx, "test", "id", "secret") },
	} {
		if err := ask(); !errors.Is(err, accountsapi.ErrRefused) {
			t.Errorf("%s: %v, want it refused", what, err)
		}
	}
	if after, err := f.client.Accounts(ctx); err != nil || len(after) != 2 {
		t.Errorf("the accounts became %+v, %v", after, err)
	}
}
