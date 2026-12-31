package client

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

// searchedTo is a long inbox searched for "mess" and scrolled to row.
func searchedTo(t *testing.T, row int) *harness {
	t.Helper()
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	hs.do(func() { hs.c.search("mess") })
	hs.scrollTo(t, row)
	return hs
}

func TestASearchThatGoesOnStaysWhereItIsScrolledTo(t *testing.T) {
	for _, c := range []struct {
		name, terms string
		row, pages  int
	}{
		{"the first page finding the same", "message", 50, 1},
		{"a later page finding the same", "message", 150, 2},
		{"a later page finding fewer", "message 1", 150, 2},
		{"a later page finding more", "mes", 150, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			hs := searchedTo(t, c.row)
			_, reading, top := hs.inView()
			before := len(hs.mail.called("Find"))
			hs.do(func() { hs.c.search(c.terms) })
			if got := len(hs.mail.called("Find")) - before; got != c.pages {
				t.Errorf("the search fetched %d pages, want %d", got, c.pages)
			}
			if _, now, at := hs.inView(); reading == "" || now != reading || at != top {
				t.Errorf("%q at %d is now %q at %d", reading, top, now, at)
			}
		})
	}
}

func TestAListOfAnotherKindStartsWithOnePage(t *testing.T) {
	for _, c := range []struct {
		name, call string
		searched   bool
		then       func(c *Client)
	}{
		{"a search that begins", "Find", false, func(c *Client) { c.search("message") }},
		{"a search that ends", "Page", true, func(c *Client) { c.search("") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			hs := newHarness(t, withLongInbox(t))
			hs.start()
			hs.pickSource(t, workInbox)
			if c.searched {
				hs.do(func() { hs.c.search("mess") })
			}
			hs.scrollTo(t, 150)
			before := len(hs.mail.called(c.call))
			hs.do(func() { c.then(hs.c) })
			if got := len(hs.mail.called(c.call)) - before; got != 1 {
				t.Errorf("%d pages were fetched, want 1", got)
			}
			if got := len(hs.messageSubjects()); got != pageSize {
				t.Errorf("%d messages are listed, want a page", got)
			}
		})
	}
}

// heldSearch begins a search for terms whose first page waits for release.
func (hs *harness) heldSearch(t *testing.T, terms string) (release func()) {
	t.Helper()
	hold := make(chan struct{})
	release = sync.OnceFunc(func() { close(hold) })
	t.Cleanup(release)
	hs.mail.set(func() { hs.mail.hold = hold })
	hs.run(func() { hs.c.search(terms) })
	waittest.Until(t, func() bool { return len(hs.mail.called("Find "+terms)) == 1 }, "the search to be asked for")
	return release
}

func TestASearchTypedOverFetchesNoFurtherPage(t *testing.T) {
	hs := searchedTo(t, 150)
	release := hs.heldSearch(t, "messa")
	hs.run(func() { hs.c.search("message 1") })
	release()
	hs.settle()
	if got := hs.mail.called("Find messa "); len(got) != 1 {
		t.Errorf("the search typed over fetched %q", got)
	}
	if got := hs.messageSubjects(); len(got) == 0 || slices.Contains(got, "Message 250") {
		t.Errorf("the list has %d rows, some of them of the search typed over", len(got))
	}
}

func TestASearchCutShortShowsWhatItFound(t *testing.T) {
	hs := searchedTo(t, 150)
	hs.do(func() { hs.c.messages.list.SetAxisOffset(widget.Column, 0) })
	release := hs.heldSearch(t, "message")
	hs.mail.set(func() { hs.mail.refused = map[string]error{"Find": errors.New("lys-mail: offline")} })
	release()
	hs.settle()
	hs.run(func() {
		m := hs.c.messages
		if terms, _ := m.cur.source.Terms(); terms != "message" || m.asked != nil || len(m.cur.items) != pageSize || m.state != listReady {
			t.Errorf("the list shows %d messages of %q", len(m.cur.items), terms)
		}
	})
	if len(hs.toasts) == 0 {
		t.Error("nothing says that the search was cut short")
	}
}
