package client

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	manySessions = 300
	manyTurns    = 200
)

// aLongTalk has the agent answer and run a command many times.
func aLongTalk() []agentsapi.What {
	var out []agentsapi.What
	for i := range manyTurns {
		id, call := agentsapi.MessageID(3*i), agentsapi.CallID(fmt.Sprintf("c%d", i))
		text := fmt.Sprintf("Answer %d.\n\n```go\nfunc a() {}\n```\n\n%s\n\n- one\n- two\n", i, strings.Repeat("Some **words** that go on for a while. ", 12))
		out = append(out,
			servicetest.Prompted(id+1, agentsapi.Text{Text: "A question about the tests"}),
			servicetest.Answered(id+2, agentsapi.Text{Text: text}, agentsapi.Call{ID: call, Tool: "shell"}),
			servicetest.Resulted(id+3, agentsapi.Result{Call: call, Status: agentsapi.StatusOK}))
	}
	return out
}

func TestTheLoadOfAWindowWithALongSession(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, func(s *servicetest.Service) {
		for i := range manySessions {
			s.Has(home(fmt.Sprintf("p%d", i%6)), agentsapi.SessionID(fmt.Sprintf("s%d", i)), fmt.Sprintf("Session %d", i), time.Duration(i)*time.Hour, servicetest.Prompted(1, agentsapi.Text{Text: "hello"}), servicetest.Answered(2, agentsapi.Text{Text: "hi"}))
		}
		s.Has(home("p0"), "long", "Long", 0, aLongTalk()...)
	}, setup{memory: Remembered{Session: "long"}})
	c, m := hs.c, hs.Meter(hs.c.Root(), windowWidth, windowHeight)
	// in and session are the window that is measured and what it is to show.
	in, session := c, agentsapi.SessionID("long")
	m.Do = func(fn func()) {
		hs.Do(fn)
		hs.service.Mu.Lock()
		cursor := hs.service.Views[session].Cursor
		hs.service.Mu.Unlock()
		hs.until("the session "+string(session), func() bool {
			is := in.page.talk.shown
			return is != nil && is.Session.ID == session && is.Cursor == cursor
		})
	}
	hs.until("the long session", func() bool { return c.page.talk.shown != nil })
	m.HoldOpening(t, windowWidth, windowHeight, func() (widget.Widget, func()) {
		in = New(c.cfg)
		in.Start()
		return in.Root(), func() { in.Close(); in = c }
	}, windowtest.Load{Allocs: 91000, Bytes: 19000000, Painted: 2170000, Asked: 3})
	m.Hold(t,
		windowtest.Step{
			Name: "scrolling the sessions", Do: func(int) { treetest.All[*widget.Scroll](c.side.root)[0].ScrollBy(0, 1) },
			Within: windowtest.Load{Allocs: 400, Bytes: 20000, Painted: 190000},
		},
		windowtest.Step{
			Name: "scrolling the session", Do: func(int) { c.page.talk.lines.View.ScrollBy(-lineStep) },
			Within: windowtest.Load{Allocs: 200, Bytes: 20000, Painted: 550000},
		},
		windowtest.Step{
			Name: "typing in the field", Do: func(int) { hs.composer().field.Insert("a") },
			Within: windowtest.Load{Allocs: 150, Bytes: 10000, Painted: 15000},
		},
		windowtest.Step{
			Name: "typing in the search", Do: func(i int) { c.side.find(windowtest.Typed("session", i)) },
			Within: windowtest.Load{Allocs: 1100, Bytes: 700000, Asked: 1},
		},
		windowtest.Step{Name: "another session", Do: func(i int) {
			session = []agentsapi.SessionID{"s1", "long"}[i%2]
			c.Open(session)
		}, Within: windowtest.Load{Allocs: 87000, Bytes: 11800000, Painted: 2070000, Asked: 2}},
	)
	m.Do(func() { session = "long"; c.Open(session); c.page.talk.lines.View.End() })
	answer := agentsapi.MessageID(3*manyTurns + 2)
	text := "Well"
	m.Do(func() {
		hs.service.Happens(session, servicetest.Prompted(answer-1, agentsapi.Text{Text: "More"}), agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: "r"}},
			servicetest.Answered(answer), agentsapi.PartSet{Message: answer, Part: agentsapi.Text{Text: text}})
	})
	m.Hold(t, windowtest.Step{Name: "an answer that goes on", Do: func(int) {
		hs.service.Happens(session, agentsapi.PartGrown{Message: answer, Offset: len(text), Text: " word"})
		text += " word"
	}, Within: windowtest.Load{Allocs: 350, Bytes: 650000, Painted: 54000}})
}
