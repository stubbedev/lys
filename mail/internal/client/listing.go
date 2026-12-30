package client

import (
	"cmp"
	"maps"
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
	source Source
	only   mailapi.Filter
	items  []mailapi.Summary
	// parts are those of items that a search found only by a part of a word, and
	// next is where it goes on.
	parts    map[int64]bool
	next     mailapi.Place
	done     bool
	expanded map[int64][]mailapi.Summary
}

func newListing(s Source, only mailapi.Filter) *listing {
	return &listing{source: s, only: only, parts: map[int64]bool{}, expanded: map[int64][]mailapi.Summary{}}
}

func (l *listing) cursor() mailapi.Cursor {
	if len(l.items) == 0 {
		return mailapi.Cursor{}
	}
	return mailapi.After(l.items[len(l.items)-1])
}

func (l *listing) add(page mailapi.Found) {
	for _, m := range page.Messages[len(page.Messages)-int(page.Parts):] {
		l.parts[m.ID] = true
	}
	l.items, l.next = append(l.items, page.Messages...), page.Next
	l.done = len(page.Messages) < pageSize
}

// follows reports whether a comes after b in the listing.
func (l *listing) follows(a, b mailapi.Summary) bool {
	if _, searched := l.source.Terms(); searched {
		if l.parts[a.ID] != l.parts[b.ID] {
			return l.parts[a.ID]
		}
		return a.ID < b.ID
	}
	return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.ID, b.ID)) < 0
}

// renew takes over top, a listing of the same messages fetched anew from the
// first on: the messages held after the last of top stay, unless some between
// may be missing. It reports whether the listing ends where it did.
func (l *listing) renew(top *listing) bool {
	for thread, list := range top.expanded {
		if _, open := l.expanded[thread]; open {
			l.expanded[thread] = list
		}
	}
	end, instead := l.cursor(), l.next.Instead
	items, done, next := top.items, top.done, top.next
	maps.Copy(l.parts, top.parts)
	if !done && next.Instead == instead {
		last := items[len(items)-1]
		if at := slices.IndexFunc(l.items, func(m mailapi.Summary) bool { return l.follows(m, last) }); at > 0 {
			items, done, next = append(items, l.items[at:]...), l.done, l.next
		}
	}
	l.items, l.done, l.next = items, done, next
	return l.cursor() == end && next.Instead == instead
}

type msgRow struct {
	mailapi.Summary
	count  int
	unread bool
	child  bool
}

// rowKey names a row across versions of the listing.
type rowKey struct {
	id, head int64
}

// rowKeys are those of rows, a message of a thread's keyed by the row that heads
// it too: the rows of one listing that keep their keys keep their order.
func rowKeys(rows []msgRow) []rowKey {
	out := make([]rowKey, len(rows))
	head := int64(0)
	for i, r := range rows {
		if !r.child {
			head = 0
		}
		out[i] = rowKey{id: r.ID, head: head}
		if !r.child {
			head = r.ID
		}
	}
	return out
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
