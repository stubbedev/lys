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

func seen(m mailapi.Summary) bool { return slices.Contains(m.Flags, mailapi.FlagSeen) }

type listing struct {
	source   Source
	only     mailapi.Filter
	items    []mailapi.Summary
	done     bool
	expanded map[int64][]mailapi.Summary
}

func newListing(s Source, only mailapi.Filter) *listing {
	return &listing{source: s, only: only, expanded: map[int64][]mailapi.Summary{}}
}

func (l *listing) before() int64 {
	if len(l.items) == 0 {
		return 0
	}
	return l.items[len(l.items)-1].ID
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

func withFlag(flags []mailapi.Flag, flag mailapi.Flag, set bool) []mailapi.Flag {
	out := slices.DeleteFunc(slices.Clone(flags), func(f mailapi.Flag) bool { return f == flag })
	if set {
		out = append(out, flag)
	}
	return out
}

func (l *listing) each(ids []int64, fn func(m *mailapi.Summary)) {
	for i := range l.items {
		if slices.Contains(ids, l.items[i].ID) {
			fn(&l.items[i])
		}
	}
	for t, list := range l.expanded {
		for i := range list {
			if slices.Contains(ids, list[i].ID) {
				fn(&l.expanded[t][i])
			}
		}
	}
}

func (l *listing) setFlag(ids []int64, flag mailapi.Flag, set bool) {
	l.each(ids, func(m *mailapi.Summary) { m.Flags = withFlag(m.Flags, flag, set) })
}

func (l *listing) drop(ids []int64) {
	gone := func(m mailapi.Summary) bool { return slices.Contains(ids, m.ID) }
	l.items = slices.DeleteFunc(l.items, gone)
	for t, list := range l.expanded {
		l.expanded[t] = slices.DeleteFunc(list, gone)
	}
}

func (l *listing) thread(thread int64) []int64 {
	var out []int64
	for _, m := range l.items {
		if m.Thread == thread {
			out = append(out, m.ID)
		}
	}
	return out
}

func (l *listing) summary(id int64) (mailapi.Summary, bool) {
	var out mailapi.Summary
	found := false
	l.each([]int64{id}, func(m *mailapi.Summary) { out, found = *m, true })
	return out, found
}
