package client

import (
	"slices"

	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	pageSize   = 100
	pageAhead  = 20
	threadSize = 200
)

type View uint8

const (
	Flat View = iota
	Threaded
)

func seen(m mailapi.Summary) bool { return slices.Contains(m.Flags, "seen") }

type listing struct {
	source   Source
	items    []mailapi.Summary
	done     bool
	expanded map[int64][]mailapi.Summary
}

func newListing(s Source) *listing {
	return &listing{source: s, expanded: map[int64][]mailapi.Summary{}}
}

func (l *listing) cursor() mailapi.Cursor {
	if len(l.items) == 0 {
		return mailapi.Cursor{}
	}
	return mailapi.After(l.items[len(l.items)-1])
}

func (l *listing) add(page []mailapi.Summary) {
	l.items = append(l.items, page...)
	l.done = len(page) < pageSize
}

type msgRow struct {
	mailapi.Summary
	count  int
	unread bool
	child  bool
}

func (r msgRow) thread() bool { return r.count > 1 }

func (l *listing) rows(v View) []msgRow {
	if v == Flat {
		out := make([]msgRow, len(l.items))
		for i, m := range l.items {
			out[i] = msgRow{Summary: m, count: 1, unread: !seen(m)}
		}
		return out
	}
	at := make(map[int64]int, len(l.items))
	heads := make([]msgRow, 0, len(l.items))
	for _, m := range l.items {
		if i, ok := at[m.Thread]; ok {
			heads[i].count++
			heads[i].unread = heads[i].unread || !seen(m)
			continue
		}
		at[m.Thread] = len(heads)
		heads = append(heads, msgRow{Summary: m, count: 1, unread: !seen(m)})
	}
	out := make([]msgRow, 0, len(heads))
	for _, h := range heads {
		out = append(out, h)
		for _, m := range l.expanded[h.Thread] {
			out = append(out, msgRow{Summary: m, count: 1, unread: !seen(m), child: true})
		}
	}
	return out
}
