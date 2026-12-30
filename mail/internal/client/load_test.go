package client

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheLoadOfAWindowWithManyMessages(t *testing.T) {
	treetest.BundledIcons(t)
	f := bigInbox(t)
	for i := range int64(bigInboxSize) {
		f.shown[100+i] = shownMail{raw: "Subject: S\r\n\r\n" + strings.Repeat(fmt.Sprintf("Line %d of the message that goes on.\r\n", i), 200)}
	}
	f.compose().identities = []mailapi.Identity{{Account: "work", Name: "Ada", Address: "ada@work.example"}}
	hs := newHarness(t, f)
	hs.start()
	c := hs.c
	win := newFrameWindow(t, hs, windowWidth, windowHeight)
	win.settle(t, "the inbox", func() bool { return len(c.messages.rows.All()) > 0 })
	m := &windowtest.Meter{Frames: win.d, Do: hs.do, Asked: func() int { return len(f.called("")) }}
	m.HoldOpening(t, windowWidth, windowHeight, func() (widget.Widget, func()) {
		c := New(c.cfg)
		c.Start()
		return c.Root(), c.Close
	}, windowtest.Load{Allocs: 22000, Bytes: 19200000, Painted: 1460000, Asked: 6})
	for c.messages.cur != nil && !c.messages.cur.done {
		hs.do(c.messages.more)
	}
	m.Hold(t,
		windowtest.Step{
			Name: "scrolling the list", Do: func(int) { c.messages.list.ScrollBy(0, 1) },
			Within: windowtest.Load{Allocs: 300, Bytes: 50000, Painted: 270000},
		},
		windowtest.Step{
			Name: "the next message", Do: func(i int) { c.messages.list.Select(i + 3) },
			Within: windowtest.Load{Allocs: 10000, Bytes: 7100000, Painted: 920000, Asked: 3},
		},
		windowtest.Step{
			Name: "a star", Do: func(int) { c.toggleFlag() },
			Within: windowtest.Load{Allocs: 400, Bytes: 1200000, Painted: 280000, Asked: 1},
		},
		windowtest.Step{
			Name: "conversations and messages in turn", Do: func(int) { c.messages.flip() },
			Within: windowtest.Load{Allocs: 15000, Bytes: 2400000, Painted: 280000},
		},
		windowtest.Step{
			Name: "new mail", Do: func(int) { c.messages.refresh(0) },
			Within: windowtest.Load{Allocs: 200, Bytes: 3600000, Painted: 270000, Asked: 1},
		},
		windowtest.Step{
			Name: "a search", Do: func(i int) { c.search(windowtest.Typed("subject", i)) },
			Within: windowtest.Load{Allocs: 3900, Bytes: 1600000, Painted: 940000, Asked: 2},
		},
		windowtest.Step{
			Name: "another folder", Do: func(i int) { c.messages.load(FolderOf("work", []string{mailapi.Inbox, "Lists"}[i%2])) },
			Within: windowtest.Load{Allocs: 1400, Bytes: 1600000, Painted: 930000, Asked: 1},
		},
	)
	hs.do(func() { c.compose(NewMessage(mailto.Mail{})) })
	hs.do(func() { c.composer.text.SetText(strings.Repeat("A line that somebody wrote in a long letter.\n", 400)) })
	m.Hold(t, windowtest.Step{
		Name: "typing in a letter", Do: func(int) { c.composer.text.Insert("a") },
		Within: windowtest.Load{Allocs: 250, Bytes: 130000, Painted: 110000},
	})
}
