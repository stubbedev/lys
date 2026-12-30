package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver/imapmemserver"
)

const message = "From: noor@example.com\r\nDate: Mon, 28 Dec 2026 17:30:00 +0000\r\nSubject: Train\r\n\r\nPlatform 4.\r\n"

func writeMessage(t *testing.T, root, folder, name, content string) {
	t.Helper()
	dir := filepath.Join(root, folder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFillDeliversEachFolder(t *testing.T) {
	root := t.TempDir()
	writeMessage(t, root, "INBOX", "1-S.eml", message)
	writeMessage(t, root, "INBOX", "2.eml", message)
	writeMessage(t, root, "Sent", "1-S.eml", message)
	user := imapmemserver.NewUser("sam", "secret")
	if err := fill(user, root); err != nil {
		t.Fatal(err)
	}
	for folder, want := range map[string][2]uint32{"INBOX": {2, 1}, "Sent": {1, 0}} {
		status, err := user.Status(folder, &imap.StatusOptions{NumMessages: true, NumUnseen: true})
		if err != nil {
			t.Fatal(err)
		}
		if got := [2]uint32{*status.NumMessages, *status.NumUnseen}; got != want {
			t.Errorf("%s holds %v messages and unread ones, want %v", folder, got, want)
		}
	}
}

func TestFillNamesTheMessageItCannotRead(t *testing.T) {
	root := t.TempDir()
	writeMessage(t, root, "INBOX", "undated.eml", "Subject: Train\r\n\r\nPlatform 4.\r\n")
	err := fill(imapmemserver.NewUser("sam", "secret"), root)
	if err == nil || !strings.Contains(err.Error(), "undated.eml") {
		t.Fatalf("got %v, want an error that names undated.eml", err)
	}
}

func TestRunRefusesWrongArguments(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, usage},
		{[]string{"imap", "127.0.0.1:993"}, usage},
		{[]string{"drag", "1", "2", "3", "4"}, usage},
		{[]string{"click", "1", "-2", "3", "4"}, "read the position"},
	} {
		if err := run(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("run(%q) = %v, want %q", tc.args, err, tc.want)
		}
	}
}

func TestRunRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, c := range []struct {
		name, args, want string
	}{
		{"nothing", "", usage},
		{"an unknown verb", "poke 1 2 3 4", usage},
		{"a click with the numbers of a drag", "click 1 2 3 4 5 6", usage},
		{"a drag with the numbers of a click", "drag 1 2 3 4", usage},
		{"a position that is no number", "move left 2 3 4", "read the position"},
		{"a time that is no number", "switch long", "read how long to hold the key"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := run(strings.Fields(c.args)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("run says %v, want %q", err, c.want)
			}
		})
	}
}
