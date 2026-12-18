package imapclient_test

import (
	"bufio"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type scripted struct {
	c        *imapclient.Client
	asked    chan string
	vanished chan string
}

func serve(t *testing.T, answer func(tag, cmd string) string) scripted {
	t.Helper()
	server, conn := net.Pipe()
	s := scripted{asked: make(chan string, 16), vanished: make(chan string, 4)}
	go func() {
		defer func() { _ = server.Close() }()
		if _, err := server.Write([]byte("* OK [CAPABILITY IMAP4rev1 CONDSTORE QRESYNC] ready\r\n")); err != nil {
			return
		}
		lines := bufio.NewReader(server)
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				return
			}
			tag, cmd, _ := strings.Cut(strings.TrimSuffix(line, "\r\n"), " ")
			s.asked <- cmd
			if _, err := server.Write([]byte(answer(tag, cmd))); err != nil {
				return
			}
		}
	}()
	s.c = imapclient.New(conn, &imapclient.Options{UnilateralDataHandler: &imapclient.UnilateralDataHandler{
		Vanished: func(uids imap.UIDSet, earlier bool) {
			if earlier {
				s.vanished <- "earlier " + uids.String()
				return
			}
			s.vanished <- uids.String()
		},
	}})
	t.Cleanup(func() { _ = s.c.Close() })
	return s
}

func TestAQResyncSelectSendsItsParametersAndReturnsVanishedAndChanged(t *testing.T) {
	s := serve(t, func(tag, cmd string) string {
		switch {
		case cmd == "ENABLE QRESYNC":
			return "* ENABLED QRESYNC\r\n" + tag + " OK enabled\r\n"
		case strings.HasPrefix(cmd, "SELECT"):
			return "* 3 EXISTS\r\n* OK [UIDVALIDITY 7] v\r\n* OK [HIGHESTMODSEQ 30] h\r\n" +
				"* VANISHED (EARLIER) 4:5,9\r\n" +
				"* 2 FETCH (UID 6 FLAGS (\\Seen) MODSEQ (25))\r\n" +
				tag + " OK [READ-WRITE] selected\r\n"
		}
		return tag + " BAD unexpected\r\n"
	})
	c, asked := s.c, s.asked
	enabled, err := c.Enable(imap.CapQResync).Wait()
	if err != nil || !enabled.Caps.Has(imap.CapQResync) {
		t.Fatalf("ENABLE QRESYNC: %+v %v", enabled, err)
	}
	var known imap.UIDSet
	known.AddRange(1, 9)
	data, err := c.Select("INBOX", &imap.SelectOptions{QResync: &imap.SelectQResync{UIDValidity: 7, ModSeq: 20, KnownUIDs: known}}).Wait()
	if err != nil {
		t.Fatal(err)
	}
	<-asked
	if got := <-asked; got != "SELECT INBOX (QRESYNC (7 20 1:9))" {
		t.Fatalf("sent %q", got)
	}
	if data.Vanished.String() != "4:5,9" || data.HighestModSeq != 30 || data.NumMessages != 3 {
		t.Fatalf("selected %+v", data)
	}
	want := []imap.SelectChange{{UID: 6, Flags: []imap.Flag{imap.FlagSeen}, ModSeq: 25}}
	if !slices.EqualFunc(data.Changed, want, func(a, b imap.SelectChange) bool {
		return a.UID == b.UID && a.ModSeq == b.ModSeq && slices.Equal(a.Flags, b.Flags)
	}) {
		t.Fatalf("changed %+v, want %+v", data.Changed, want)
	}
}

func TestAVanishedOutsideASelectReachesTheHandlerAndKeepsTheClient(t *testing.T) {
	s := serve(t, func(tag, cmd string) string {
		switch {
		case strings.HasPrefix(cmd, "SELECT"):
			return "* 5 EXISTS\r\n" + tag + " OK selected\r\n"
		case cmd == "NOOP":
			return "* VANISHED 3,5\r\n* VANISHED (EARLIER) 8\r\n" + tag + " OK noop\r\n"
		}
		return tag + " BAD unexpected\r\n"
	})
	c := s.c
	if _, err := c.Select("INBOX", nil).Wait(); err != nil {
		t.Fatal(err)
	}
	if err := c.Noop().Wait(); err != nil {
		t.Fatalf("a NOOP answered with VANISHED: %v", err)
	}
	got := []string{<-s.vanished, <-s.vanished}
	if !slices.Equal(got, []string{"3,5", "earlier 8"}) {
		t.Fatalf("the handler heard %q", got)
	}
	if n := c.Mailbox().NumMessages; n != 3 {
		t.Fatalf("after two vanished of five the mailbox holds %d", n)
	}
	select {
	case <-c.Closed():
		t.Fatal("the client closed on VANISHED")
	case <-time.After(10 * time.Millisecond):
	}
}

func TestEnableRefusesWhatTheClientCannotParse(t *testing.T) {
	s := serve(t, func(tag, _ string) string { return tag + " OK\r\n" })
	if _, err := s.c.Enable(imap.Cap("UTF8=ONLY")).Wait(); err == nil {
		t.Fatal("enabled an extension the client does not speak")
	}
}
