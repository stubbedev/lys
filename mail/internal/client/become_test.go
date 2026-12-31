package client

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
)

func bareMessageList() *messageList {
	m := &messageList{cur: newListing(Unified(), mailapi.Filter{}), again: notAgain}
	m.listRows()
	m.list.SetSelectionMode(widget.SelectionBrowse)
	return m
}

func TestSwitchingTheViewCopiesEachRowAFixedNumberOfTimes(t *testing.T) {
	grown := func(messages int) uint64 {
		m := bareMessageList()
		for i := range int64(messages) {
			m.cur.items = append(m.cur.items, mailapi.Summary{ID: i + 1, Thread: i / 2})
		}
		m.rows.Answer(m.of, m.cur.rows(Threaded))
		return testbuild.Allocated(func() {
			m.rows.Answer(m.of, m.cur.rows(Flat))
			m.rows.Answer(m.of, m.cur.rows(Threaded))
		}).Bytes
	}
	const factor, slack = 8, 2
	if small, large := grown(250), grown(250*factor); large > slack*factor*small {
		t.Errorf("switching the view of 250 messages allocates %d bytes, of %d %d: more than in proportion", small, 250*factor, large)
	}
}
