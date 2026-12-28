package itemsync

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// words are rules under which an item is one word, in any case, and two
// changes never go together but to add up as "a+b" when both add to "".
type words struct{}

func (words) Same(a, b Content) bool { return strings.EqualFold(a.Data, b.Data) }

func (words) Merge(base, local, remote Content) (Content, bool) {
	return Content{Data: local.Data + "+" + remote.Data}, base.Data == ""
}

func (words) Copy(c Content, id ID) Content { return Content{Data: c.Data + "@" + string(id)} }

func word(s string) *Content { return &Content{Data: s} }

func TestWhatBecomesOfAnItemTheServerChanged(t *testing.T) {
	due := time.Unix(5, 0)
	base := func(s string) *Revision { return &Revision{ETag: "1", Content: *word(s)} }
	mint := func() (ID, Name) { return "new", "newname" }
	was := func(b *Revision, e *Edit) Record {
		r := Record{ID: "x", Name: "n", Base: b, Edit: e}
		if b != nil {
			r.Ref = "/x"
		}
		if e != nil {
			e.Due = due
		}
		return r
	}
	const none = "-"
	for _, tc := range []struct {
		name   string
		record Record
		remote string
		// base and edit are what x then holds, none for no Edit, and "" for
		// a deletion.
		edit     string
		copy     string
		conflict *Conflict
	}{
		{"nothing was changed here", was(base("a"), nil), "b", none, "", nil},
		{"only here", was(base("a"), &Edit{Content: word("b")}), "a", "b", "", nil},
		{"only here, and the server wrote it its own way", was(base("a"), &Edit{Content: word("b")}), "A", "b", "", nil},
		{"both the same", was(base("a"), &Edit{Content: word("b")}), "B", none, "", nil},
		{"both, and they merge", was(base(""), &Edit{Content: word("b")}), "c", "b+c", "", nil},
		{"both, and they do not", was(base("a"), &Edit{Content: word("b")}), "c", none, "b@new", &Conflict{Copied, "x", "new"}},
		{"deleted here", was(base("a"), &Edit{}), "a", "", "", nil},
		{"deleted here, changed there", was(base("a"), &Edit{}), "c", none, "", &Conflict{Restored, "x", ""}},
		{"sent, and it landed", was(base("a"), &Edit{Content: word("b"), Sent: &Sent{word("b")}}), "B", none, "", nil},
		{"sent and landed, then changed again", was(base("a"), &Edit{Content: word("c"), Sent: &Sent{word("b")}}), "b", "c", "", nil},
		{"sent and landed, then deleted", was(base("a"), &Edit{Sent: &Sent{word("b")}}), "b", "", "", nil},
		{"sent and landed, then changed back", was(base("a"), &Edit{Content: word("a"), Sent: &Sent{word("b")}}), "b", "a", "", nil},
		{"sent, and it is not known whether another change followed it", was(base("a"), &Edit{Content: word("a"), Sent: &Sent{word("b")}}), "c", none, "a@new", &Conflict{Copied, "x", "new"}},
		{"a deletion that was sent, then undone", was(base("a"), &Edit{Content: word("a"), Sent: &Sent{}}), "a", none, "", nil},
		{"made here, and changed there since", was(nil, &Edit{Content: word("b"), Sent: &Sent{word("b")}}), "c", none, "", nil},
		{"made here, changed here and there since", was(nil, &Edit{Content: word("c"), Sent: &Sent{word("b")}}), "d", none, "c@new", &Conflict{Copied, "x", "new"}},
	} {
		got := meet(tc.record, Item{Ref: "/x", ETag: "2", Content: *word(tc.remote)}, sense{Rules: words{}}, mint)
		want := result{conflict: tc.conflict}
		kept := Record{ID: "x", Name: "n", Ref: "/x", Base: &Revision{ETag: "2", Content: *word(tc.remote)}}
		switch tc.edit {
		case none:
		case "":
			kept.Edit = &Edit{Due: due}
		default:
			kept.Edit = &Edit{Content: word(tc.edit), Due: due}
		}
		want.keep = []Record{kept}
		if tc.copy != "" {
			want.keep = append(want.keep, Record{ID: "new", Name: "newname", Edit: &Edit{Content: word(tc.copy), Due: due}})
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, want)
		}
	}
}

func TestAnItemTwiceFoundIsOne(t *testing.T) {
	mint := func() (ID, Name) { return "new", "newname" }
	held := &Revision{ETag: "1", Content: *word("a")}
	own := Record{ID: "own", Name: "n", Ref: "/x", Base: held}
	twin := Record{ID: "twin", Name: "m", Ref: "/x", Base: held}
	edited := func(r Record, c *Content) Record { r.Edit = &Edit{Content: c}; return r }
	for _, tc := range []struct {
		name      string
		own, twin Record
		keep      []Record
		replaces  bool
	}{
		{"neither changed", own, twin, []Record{own}, true},
		{"the first changed", edited(own, word("b")), twin, []Record{edited(own, word("b"))}, true},
		{"the twin changed", own, edited(twin, word("b")), nil, false},
		{"the first deleted, the twin changed", edited(own, nil), edited(twin, word("b")), nil, false},
		{"both changed", edited(own, word("b")), edited(twin, word("c")), []Record{{ID: "own", Name: "newname", Edit: &Edit{Content: word("b@own")}}}, false},
	} {
		got, replaces := adopted(tc.own, tc.twin, sense{Rules: words{}}, mint)
		if !reflect.DeepEqual(got.keep, tc.keep) || replaces != tc.replaces {
			t.Errorf("%s: %+v, %v", tc.name, got.keep, replaces)
		}
	}
}

func TestARefusalIsOfWhatWasSent(t *testing.T) {
	why := errors.New("no")
	sent := Record{ID: "x", Edit: &Edit{Content: word("a"), Sent: &Sent{word("a")}}}
	if got := sent.refused(why); got.Edit.State != Refused || got.Edit.Failure != "no" || got.Edit.Sent != nil {
		t.Errorf("%+v", got.Edit)
	}
	since := *sent.changed(word("b"), time.Time{})
	if got := since.refused(why); got.Edit.State != Queued || *got.Edit.Content != *word("b") || got.Edit.Sent != nil {
		t.Errorf("a change made since: %+v", got.Edit)
	}
	if got := sent.changed(nil, time.Time{}).refused(why); got != nil {
		t.Errorf("an item deleted since, which was never there: %+v", got)
	}
}
