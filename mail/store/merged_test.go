package store

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestMergedPagesVisitEveryMessageOfTheFoldersOnceNewestFirst(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	work, home := folderOf(t, s, "work", "INBOX"), folderOf(t, s, "home", "INBOX")
	other := folderOf(t, s, "work", "Lists")
	var want []MessageID
	for i, f := range []Folder{work, home, work, home, home, work, home} {
		m := message(UID(i+1), 0, "")
		m.Envelope.Date = epoch.Add(time.Duration(i/2) * time.Hour)
		want = append(want, add(t, s, f, m)...)
	}
	add(t, s, other, message(99, 0, ""))
	var seen []MessageID
	var after *Cursor
	for range 10 {
		page, err := s.Merged(ctx, []FolderID{work.ID, home.ID}, Filter{}, after, 3)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		if !slices.IsSortedFunc(page, newestFirst) {
			t.Fatalf("a page out of order: %+v", page)
		}
		for _, m := range page {
			seen = append(seen, m.ID)
		}
		last := page[len(page)-1]
		after = &Cursor{Date: last.Date, ID: last.ID}
	}
	if got := slices.Sorted(slices.Values(seen)); !slices.Equal(got, slices.Sorted(slices.Values(want))) || len(seen) != len(want) {
		t.Fatalf("merged pages visited %v, want each of %v once", seen, want)
	}
	if none, err := s.Merged(ctx, nil, Filter{}, nil, 5); err != nil || len(none) != 0 {
		t.Fatalf("no folders: %v %v", none, err)
	}
	if _, err := s.Merged(ctx, make([]FolderID, MaxMerged+1), Filter{}, nil, 5); err == nil {
		t.Fatal("a page of too many folders was served")
	}
	if _, err := s.Merged(ctx, []FolderID{work.ID}, Filter{}, nil, MaxPage+1); err == nil {
		t.Fatal("a page past the limit was served")
	}
}

func TestNewestOfTakesTheNewestAcrossLists(t *testing.T) {
	at := func(h int, id MessageID) Summary {
		return Summary{ID: id, Date: epoch.Add(time.Duration(h) * time.Hour)}
	}
	got := newestOf([][]Summary{{at(5, 1), at(3, 4)}, {at(5, 2), at(4, 3), at(1, 9)}, nil}, 4)
	var ids []MessageID
	for _, m := range got {
		ids = append(ids, m.ID)
	}
	if want := []MessageID{2, 1, 3, 4}; !slices.Equal(ids, want) {
		t.Fatalf("newest of the lists %v, want %v", ids, want)
	}
}

func TestIDsByUIDNamesTheStoredMessagesOfAFolderAlone(t *testing.T) {
	s := openStore(t)
	f, other := folderOf(t, s, "work", "INBOX"), folderOf(t, s, "work", "Archive")
	ids := add(t, s, f, message(5, 0, "a"), message(6, 0, "b"))
	add(t, s, other, message(7, 0, "c"))
	got, err := s.IDsByUID(context.Background(), f.ID, []UID{5, 6, 7, 99})
	if err != nil || len(got) != 2 || got[5] != ids[0] || got[6] != ids[1] {
		t.Fatalf("ids by uid %v %v", got, err)
	}
}
