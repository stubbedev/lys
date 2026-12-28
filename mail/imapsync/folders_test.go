package imapsync

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/mail/imapsync/greeting"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type recorded struct {
	greeting string
	list     string
}

var (
	exchange = recorded{greeting: "* OK The Microsoft Exchange IMAP4 service is ready. [TQBOADIAUABSADAANgBDAEEAMAAwADMAMQAuAG4AYQBtAHAAcgBkADAANgAuAHAAcgBvAGQALgBvAHUAdABsAG8AbwBrAC4AYwBvAG0A]", list: "exchange-list.txt"}
	dovecot  = recorded{greeting: "* OK [CAPABILITY IMAP4rev1 SASL-IR LOGIN-REFERRALS ID ENABLE IDLE LITERAL+] Dovecot ready.", list: "dovecot-list.txt"}
)

func replay(t *testing.T, r recorded) (*imapclient.Client, *greeting.Conn) {
	t.Helper()
	list, err := os.ReadFile(filepath.Join("testdata", r.list))
	if err != nil {
		t.Fatal(err)
	}
	server, client := net.Pipe()
	t.Cleanup(func() { _ = server.Close() })
	go func() {
		w := bufio.NewWriter(server)
		answer := func(lines ...string) bool {
			for _, l := range lines {
				_, _ = w.WriteString(l)
			}
			return w.Flush() == nil
		}
		if !answer(r.greeting + "\r\n") {
			return
		}
		lines := bufio.NewScanner(server)
		for lines.Scan() {
			tag, rest, _ := strings.Cut(lines.Text(), " ")
			cmd, _, _ := strings.Cut(rest, " ")
			var ok bool
			switch strings.ToUpper(cmd) {
			case "LIST":
				ok = answer(string(list), tag+" OK LIST completed.\r\n")
			default:
				ok = answer(tag + " BAD unexpected\r\n")
			}
			if !ok {
				return
			}
		}
	}()
	g := greeting.Watch(client)
	c := imapclient.New(g, nil)
	t.Cleanup(func() { _ = c.Close() })
	return c, g
}

func syncedOf(t *testing.T, a accountsapi.Account, r recorded) []store.Mailbox {
	t.Helper()
	c, g := replay(t, r)
	lists, err := c.List("", "*", nil).Collect()
	if err != nil {
		t.Fatal(err)
	}
	return syncedFolders(a, identify(g.Text()), lists)
}

func listedNames(list []store.Mailbox) []string {
	out := make([]string, len(list))
	for i, l := range list {
		out[i] = l.Name
	}
	return out
}

func TestExchangeSyncsItsMailFoldersAloneAndNoneThatCannotHoldMail(t *testing.T) {
	got := syncedOf(t, testAccount(), exchange)
	want := []string{"Archive", "Deleted Items", "Deleted Items/Mailspring", "Deleted Items/Mailspring/Snoozed", "Drafts", mailapi.Inbox, "Junk Email", "Scheduled", "Sent Items"}
	if names := listedNames(got); !slices.Equal(names, want) {
		t.Fatalf("Exchange synced %q, want %q", names, want)
	}
	roles := map[string]mailapi.Role{}
	for _, l := range got {
		roles[l.Name] = l.Role
		if l.Delim != "/" {
			t.Errorf("%q has the delimiter %q", l.Name, l.Delim)
		}
	}
	if roles["Sent Items"] != mailapi.RoleSent || roles["Junk Email"] != mailapi.RoleJunk || roles[mailapi.Inbox] != mailapi.RoleInbox {
		t.Errorf("roles %v", roles)
	}
}

func TestAWatchedFolderIsSyncedEvenWhenExchangeHoldsNoMailInIt(t *testing.T) {
	a := testAccount()
	a.Mail.Watch = append(a.Mail.Watch, "Notes", "Shared")
	got := listedNames(syncedOf(t, a, exchange))
	if !slices.Contains(got, "Notes") || slices.Contains(got, "Calendar") {
		t.Fatalf("with Notes watched, Exchange synced %q", got)
	}
	if slices.Contains(got, "Shared") || slices.Contains(got, "Gone") {
		t.Fatalf("a folder that cannot be selected was synced: %q", got)
	}
}

func TestAnotherServersNotesAndCalendarAreMailFolders(t *testing.T) {
	got := listedNames(syncedOf(t, testAccount(), dovecot))
	want := []string{"Archive", "Drafts", mailapi.Inbox, "Notes", "Calendar", "Sent", "Trash"}
	if !slices.Equal(got, want) {
		t.Fatalf("Dovecot synced %q, want %q", got, want)
	}
}

func TestAHiddenFolderIsSyncedOnlyWhenWatched(t *testing.T) {
	a := testAccount()
	a.Mail.Hide = []string{"Archive", "Trash"}
	a.Mail.Watch = append(a.Mail.Watch, "Trash")
	got := listedNames(syncedOf(t, a, dovecot))
	if slices.Contains(got, "Archive") || !slices.Contains(got, "Trash") || !slices.Contains(got, "Notes") {
		t.Fatalf("with Archive hidden and Trash hidden but watched, synced %q", got)
	}
}
