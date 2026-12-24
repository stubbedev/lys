package client

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/mail/mailapi"
)

func TestSideRowsSumTheInboxesAndOrderFoldersByRole(t *testing.T) {
	accounts := []mailapi.Account{{ID: "a"}, {ID: "b"}}
	rows := sideRows(accounts, map[string][]mailapi.Folder{
		"a": {{Name: "Zeta"}, {Name: "Bin", Role: "trash", Unread: 4}, {Name: mailapi.Inbox, Role: "inbox", Unread: 3}, {Name: "Alpha"}, {Name: "Drafts", Role: "drafts"}},
		"b": {{Name: mailapi.Inbox, Role: "inbox", Unread: 5}},
	}, nil, nil)
	var got []Source
	for _, r := range rows {
		got = append(got, r.src)
	}
	want := []Source{Unified(), FolderOf("a", mailapi.Inbox), FolderOf("a", "Drafts"), FolderOf("a", "Bin"), FolderOf("a", "Alpha"), FolderOf("a", "Zeta"), FolderOf("b", mailapi.Inbox)}
	if !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	if rows[0].unread != 8 || rows[1].unread != 3 || rows[3].unread != 4 {
		t.Fatalf("unread %d, %d, %d: the trash counts apart from the inboxes", rows[0].unread, rows[1].unread, rows[3].unread)
	}
	if rowOf(rows, FolderOf("b", "Nope")) != -1 || rowOf(rows, FolderOf("a", "Bin")) != 3 {
		t.Fatal("rowOf found the wrong row")
	}
	if only := sideRows(nil, nil, nil, nil); len(only) != 1 || !only[0].src.Unified() {
		t.Fatalf("no accounts: %v", only)
	}
}

func TestAFoldedAccountKeepsItsHeaderAndInboxCountButHidesItsFolders(t *testing.T) {
	accounts := []mailapi.Account{{ID: "a"}, {ID: "b"}}
	folders := map[string][]mailapi.Folder{
		"a": {{Name: mailapi.Inbox, Role: "inbox", Unread: 3}, {Name: "Sent", Role: "sent"}},
		"b": {{Name: mailapi.Inbox, Role: "inbox", Unread: 5}, {Name: "Notes"}},
	}
	rows := sideRows(accounts, folders, map[string]bool{"a": true}, nil)
	var got []Source
	for _, r := range rows {
		got = append(got, r.src)
	}
	want := []Source{Unified(), FolderOf("a", mailapi.Inbox), FolderOf("b", mailapi.Inbox), FolderOf("b", "Notes")}
	if !slices.Equal(got, want) {
		t.Fatalf("with a folded rows %v, want %v", got, want)
	}
	if !rows[1].folded || rows[2].folded || rows[0].unread != 8 || rows[1].unread != 3 {
		t.Fatalf("folded %v %v, unread %d %d: want a folded with its count kept", rows[1].folded, rows[2].folded, rows[0].unread, rows[1].unread)
	}
}

func TestAListingGroupsByThreadInTheOrderOfItsNewestMessage(t *testing.T) {
	l := newListing(Unified(), mailapi.Filter{})
	l.add([]mailapi.Summary{summary(9, 1, 0, "A", "a3", "seen"), summary(8, 2, 1, "B", "b2"), summary(7, 1, 2, "A", "a2"), summary(6, 3, 3, "C", "c1", "seen")})
	if !l.done || l.cursor() != (mailapi.Cursor{Date: now.Add(-3 * 3600e9).Unix(), ID: 6}) {
		t.Fatalf("done %v cursor %+v", l.done, l.cursor())
	}
	heads := l.rows(Threaded)
	if len(heads) != 3 || heads[0].ID != 9 || heads[0].count != 2 || !heads[0].unread || heads[2].unread {
		t.Fatalf("threaded rows %+v", heads)
	}
	l.expanded[1] = []mailapi.Summary{summary(7, 1, 2, "A", "a2"), summary(9, 1, 0, "A", "a3", "seen")}
	open := l.rows(Threaded)
	if len(open) != 5 || !open[1].child || !open[2].child || open[3].ID != 8 {
		t.Fatalf("expanded rows %+v", open)
	}
	if flat := l.rows(Flat); len(flat) != 4 || flat[2].ID != 7 || flat[2].child {
		t.Fatalf("flat rows %+v", flat)
	}
	full := newListing(Unified(), mailapi.Filter{})
	page := make([]mailapi.Summary, pageSize)
	full.add(page)
	if full.done {
		t.Fatal("a full page ended the listing")
	}
}
