package accounts

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/logtest"
)

func accountUsers() []User {
	return []User{{Name: "ada"}, {Name: "temp_root"}, {Name: "bob"}, {Name: "carol"}}
}

func names(users []User) []string {
	got := make([]string, 0, len(users))
	for _, u := range users {
		got = append(got, u.Name)
	}
	return got
}

func accountsDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAnAccountMarkedASystemAccountIsNamed(t *testing.T) {
	dir := accountsDir(t, map[string]string{
		"temp_root": "[User]\nLanguage=\nSystemAccount=true\n",
		"bob":       "[User]\nSystemAccount=false\nIcon=/var/lib/AccountsService/icons/bob\n",
		"carol":     "[InputSource0]\nSystemAccount=true\n[User]\nXSession=sway\n",
	})
	if got, want := System(dir, accountUsers()), []string{"temp_root"}; !slices.Equal(got, want) {
		t.Errorf("system accounts = %v, want %v", got, want)
	}
}

func TestNoAccountIsASystemAccountWithoutTheFiles(t *testing.T) {
	if got := System(filepath.Join(t.TempDir(), "absent"), accountUsers()); len(got) != 0 {
		t.Errorf("system accounts = %v, want none", got)
	}
}

func TestAnUnreadableFileListsItsAccountAndSaysWhy(t *testing.T) {
	dir := accountsDir(t, map[string]string{"bob": "[User]\nSystemAccount=true\n"})
	if err := os.Mkdir(filepath.Join(dir, "temp_root"), 0o700); err != nil {
		t.Fatal(err)
	}
	logs := logtest.Capture(t)
	if got, want := System(dir, accountUsers()), []string{"bob"}; !slices.Equal(got, want) {
		t.Errorf("system accounts = %v, want %v", got, want)
	}
	if !strings.Contains(logs.String(), "greeter: listing temp_root:") {
		t.Errorf("log = %q, want the reason", logs.String())
	}
}

func TestSystemAccountsAreLeftOutOfTheList(t *testing.T) {
	logs := logtest.Capture(t)
	got := names(withoutSystem(accountUsers(), []string{"temp_root"}))
	if want := []string{"ada", "bob", "carol"}; !slices.Equal(got, want) {
		t.Errorf("listed = %v, want %v", got, want)
	}
	if !strings.Contains(logs.String(), "not listing temp_root:") {
		t.Errorf("log = %q, want the left-out account named", logs.String())
	}
}

func TestEveryoneIsListedWhenNoAccountIsASystemAccount(t *testing.T) {
	if got, want := names(withoutSystem(accountUsers(), nil)), names(accountUsers()); !slices.Equal(got, want) {
		t.Errorf("listed = %v, want %v", got, want)
	}
}

const passwd = `root:x:0:0:root:/root:/bin/bash
daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin
bob:x:1001:1001::/home/bob:/bin/bash
alice:x:1000:1000:Alice Wonder,,,:/home/alice:/bin/zsh
svc:x:998:998:service:/var/lib/svc:/usr/sbin/nologin
nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin
carol:x:1002:1002:Carol:/home/carol:/bin/false
dave:x:30500:30500:Dave:/home/dave:/bin/sh
garbage
`

func TestTheUserListIsTheAccountsInRangeWithALoginShell(t *testing.T) {
	users := usersOf(passwd, useraccount.UIDRange{Min: 1000, Max: 29999})
	if len(users) != 2 || users[0].Name != "alice" || users[1].Name != "bob" {
		t.Fatalf("users = %+v, want alice and bob", users)
	}
	if users[0].DisplayName != "Alice Wonder" || users[1].DisplayName != "bob" || users[0].Home != "/home/alice" || users[0].UID != 1000 || users[1].UID != 1001 {
		t.Errorf("fields: %+v", users)
	}
	if got := usersOf(passwd, useraccount.DefaultUIDRange); len(got) != 3 || got[2].Name != "dave" {
		t.Errorf("by the default range: %+v, want dave listed too", got)
	}
	if len(usersOf("garbage\nno:fields\n", useraccount.DefaultUIDRange)) != 0 {
		t.Error("malformed lines kept")
	}
}

func TestTheRememberedUserIsTheLastElseTheOnlyOne(t *testing.T) {
	ada, bob := User{Name: "ada", UID: 1000}, User{Name: "bob", UID: 1001}
	if u, ok := Remembered([]User{ada, bob}, "bob"); !ok || u != bob {
		t.Errorf("the remembered user: %+v, %v", u, ok)
	}
	if u, ok := Remembered([]User{ada}, ""); !ok || u != ada {
		t.Errorf("the only user: %+v, %v", u, ok)
	}
	if u, ok := Remembered([]User{ada, bob}, "carol"); ok {
		t.Errorf("an unknown remembered user among several: %+v", u)
	}
}
