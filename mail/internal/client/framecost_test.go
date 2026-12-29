package client

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
)

const bigInboxSize = 2000

func bigInbox(t *testing.T) *fakeMail {
	f := twoAccounts(t)
	list := make([]mailapi.Summary, bigInboxSize)
	for i := range list {
		var flags []mailapi.Flag
		if i%2 == 1 {
			flags = []mailapi.Flag{mailapi.FlagSeen}
		}
		list[i] = summary(int64(100+i), int64(1000+i/3), i, fmt.Sprintf("Sender %d", i), fmt.Sprintf("Subject %d", i), flags...)
	}
	f.lists[FolderOf("work", mailapi.Inbox)] = list
	return f
}

func listFrames(t *testing.T, hs *harness, win *frameWindow, name string, n int, step func(i int)) treetest.Scenario {
	t.Helper()
	s := treetest.Scenario{Name: name}
	for i := range n {
		hs.run(func() {
			step(i)
			s.Frames = append(s.Frames, win.d.Frame(t))
		})
		hs.settle()
	}
	return s
}

func TestMessageListFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	hs := newHarness(t, bigInbox(t))
	hs.start()
	win := newFrameWindow(t, hs, 1280, 800)
	win.settle(t, "the inbox", func() bool { return len(hs.c.messages.rows.All()) > 0 })
	list := hs.c.messages.list
	t.Log(listFrames(t, hs, win, "toggle read", 40, func(int) { hs.c.toggleRead() }))
	t.Log(listFrames(t, hs, win, "toggle flag", 40, func(int) { hs.c.toggleFlag() }))
	t.Log(listFrames(t, hs, win, "next message", 40, func(int) { list.KeyAction(widget.KeyDown, 0) }))
	t.Log(listFrames(t, hs, win, "scroll", 60, func(int) { list.ScrollBy(0, 1) }))
	t.Log(listFrames(t, hs, win, "flip view", 20, func(int) { hs.c.messages.flip() }))
}
