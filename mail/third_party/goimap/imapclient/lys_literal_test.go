package imapclient_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

var wholeMessage = &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{{Peek: true}}}

func fetching(t *testing.T, announced int, sent []byte) *imapclient.Client {
	t.Helper()
	server, conn := net.Pipe()
	go func() {
		defer func() { _ = server.Close() }()
		if _, err := io.WriteString(server, "* PREAUTH [CAPABILITY IMAP4rev1] ready\r\n"); err != nil {
			return
		}
		lines := bufio.NewReader(server)
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				return
			}
			tag, _, _ := strings.Cut(line, " ")
			if _, err := fmt.Fprintf(server, "* 1 FETCH (UID 4 BODY[] {%d}\r\n", announced); err != nil {
				return
			}
			if _, err := server.Write(sent); err != nil || len(sent) < announced {
				return
			}
			if _, err := fmt.Fprintf(server, ")\r\n%s OK done\r\n", tag); err != nil {
				return
			}
		}
	}()
	c := imapclient.New(conn, nil)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestAFetchedLiteralIsReadIntoABufferOfItsSize(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	want := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	c := fetching(t, len(want), want)
	var got []*imapclient.FetchMessageBuffer
	var err error
	fetch := func() { got, err = c.Fetch(imap.UIDSetNum(4), wholeMessage).Collect() }
	allocated := testbuild.AllocatedAfter(fetch, fetch)
	if err != nil || len(got) != 1 || !bytes.Equal(got[0].FindBodySection(wholeMessage.BodySection[0]), want) {
		t.Fatalf("fetched %d messages: %v", len(got), err)
	}
	if budget := uint64(len(want) + 16<<10); allocated.Bytes > budget {
		t.Fatalf("a literal of %d bytes allocated %d, budget %d", len(want), allocated.Bytes, budget)
	}
}

func TestALiteralTheConnectionEndsInIsAnErrorNotAShorterMessage(t *testing.T) {
	for _, announced := range []int{11, 65<<20 + 5} {
		c := fetching(t, announced, []byte("ten bytes."))
		if _, err := c.Fetch(imap.UIDSetNum(4), wholeMessage).Collect(); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("10 of %d bytes: %v", announced, err)
		}
	}
}

func TestAnEmptyLiteralIsAnEmptyMessage(t *testing.T) {
	got, err := fetching(t, 0, nil).Fetch(imap.UIDSetNum(4), wholeMessage).Collect()
	if err != nil || len(got) != 1 {
		t.Fatalf("fetched %d messages: %v", len(got), err)
	}
	if raw := got[0].FindBodySection(wholeMessage.BodySection[0]); raw == nil || len(raw) != 0 {
		t.Fatalf("an empty message reads %q", raw)
	}
}
