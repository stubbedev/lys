package client

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
)

func bareMessageList() *messageList {
	m := &messageList{cur: newListing(Unified(), mailapi.Filter{}), again: notAgain}
	m.list = widget.NewList(msgModel{m: m}, 0)
	m.list.SetSelectionMode(widget.SelectionBrowse)
	return m
}

func TestBecomingAnotherListingKeepsTheSelectedMessage(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	listing := func() []msgRow {
		var rows []msgRow
		for id := range int64(40) {
			if r.IntN(3) > 0 {
				rows = append(rows, msgRow{ID: id + 1, count: r.IntN(3)})
			}
		}
		return rows
	}
	m := bareMessageList()
	m.become(listing())
	for range 300 {
		at := r.IntN(len(m.rows))
		m.list.Select(at)
		picked := m.rows[at].ID
		now := listing()
		m.become(now)
		if !slices.EqualFunc(m.rows, now, func(a, b msgRow) bool { return a.ID == b.ID && a.count == b.count }) || (msgModel{m: m}).Len() != len(now) {
			t.Fatalf("the list holds %d rows, want the %d of the new listing", msgModel{m: m}.Len(), len(now))
		}
		selected := m.selectedID()
		if stays := slices.ContainsFunc(now, func(r msgRow) bool { return r.ID == picked }); stays && selected != picked || !stays && selected != 0 {
			t.Fatalf("message %d, still listed: %v, was selected and now %d is", picked, stays, selected)
		}
	}
}

func TestSwitchingTheViewCopiesEachRowAFixedNumberOfTimes(t *testing.T) {
	grown := func(messages int) uint64 {
		m := bareMessageList()
		for i := range int64(messages) {
			m.cur.items = append(m.cur.items, mailapi.Summary{ID: i + 1, Thread: i / 2})
		}
		m.become(m.cur.rows(Threaded))
		return testbuild.Allocated(func() {
			m.become(m.cur.rows(Flat))
			m.become(m.cur.rows(Threaded))
		}).Bytes
	}
	const factor, slack = 8, 2
	if small, large := grown(250), grown(250*factor); large > slack*factor*small {
		t.Errorf("switching the view of 250 messages allocates %d bytes, of %d %d: more than in proportion", small, 250*factor, large)
	}
}
