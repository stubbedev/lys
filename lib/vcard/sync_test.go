package vcard

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
)

func written(lines ...string) itemsync.Content {
	return itemsync.Content{Type: mediatype.VCard, Data: "BEGIN:VCARD\nVERSION:3.0\nUID:u1\n" + strings.Join(lines, "\n") + "\nEND:VCARD\n"}
}

func TestChangesToACardAreMergedByDetail(t *testing.T) {
	name := []string{"FN:Ada Lovelace", "N:Lovelace;Ada;;;"}
	with := func(lines ...string) itemsync.Content {
		return written(append(append([]string{}, name...), lines...)...)
	}
	for _, tc := range []struct {
		name                string
		base, local, remote itemsync.Content
		// want is empty for two changes that exclude each other.
		want itemsync.Content
	}{
		{"two details", with(), with("TEL;TYPE=CELL:1"), with("EMAIL:a@b"), with("TEL;TYPE=CELL:1", "EMAIL:a@b")},
		{"two addresses", with("EMAIL:a@b"), with("EMAIL:a@b", "EMAIL:c@d"), with("EMAIL:e@f"), with("EMAIL:e@f", "EMAIL:c@d")},
		{"one address put in another's place on both sides", with("EMAIL:a@b"), with("EMAIL:c@d"), with("EMAIL:e@f"), itemsync.Content{}},
		{"the name", with(), written("FN:Ada King", "N:King;Ada;;;"), written("FN:Ada L", "N:L;Ada;;;"), itemsync.Content{}},
		{"half the name on each side", with(), written("FN:Ada King", name[1]), written(name[0], "N:King;Ada;;;"), itemsync.Content{}},
		{"a type and a mark", with("TEL;TYPE=CELL:1"), with("TEL;TYPE=CELL;PREF=1:1"), with("TEL;TYPE=WORK:1"), with("TEL;PREF=1;TYPE=WORK:1")},
		{"revisions", with("REV:20260101T000000Z"), with("REV:20260102T000000Z", "NOTE:x"), with("REV:20260103T000000Z", "TITLE:y"), with("NOTE:x", "TITLE:y")},
		{
			"labels in groups of one name", with(), with("item1.TEL:1", "item1.X-ABLabel:Boat"), with("item1.TEL:2", "item1.X-ABLabel:Car"),
			with("item1.TEL:2", "item1.X-ABLabel:Car", "item2.TEL:1", "item2.X-ABLabel:Boat"),
		},
		{"a label changed twice", with("item1.TEL:1", "item1.X-ABLabel:Boat"), with("item1.TEL:1", "item1.X-ABLabel:Car"), with("item1.TEL:1", "item1.X-ABLabel:Hut"), itemsync.Content{}},
		{"a label and a type", with("item1.TEL:1", "item1.X-ABLabel:Boat"), with("item1.TEL:1", "item1.X-ABLabel:Car"), with("item1.TEL:1", "item1.X-ABLabel:Boat", "NOTE:x"), with("item1.TEL:1", "item1.X-ABLabel:Car", "NOTE:x")},
	} {
		for _, turned := range []bool{false, true} {
			local, remote := tc.local, tc.remote
			if turned {
				local, remote = remote, local
			}
			got, ok := Rules{}.Merge(tc.base, local, remote)
			if ok != (tc.want.Data != "") || ok && !(Rules{}).Same(got, tc.want) {
				t.Errorf("%s (turned %v): %v\n%s\nwant\n%s", tc.name, turned, ok, got.Data, tc.want.Data)
			}
			if !ok || !strings.Contains(tc.want.Data, "X-ABLabel:Boat") {
				continue
			}
			cards, err := Read([]byte(got.Data))
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range cards[0].Phones {
				if want := map[string]string{"1": "Boat", "2": "Car"}[p.Value]; p.Label != want {
					t.Errorf("%s (turned %v): the number %s is labelled %q, want %q", tc.name, turned, p.Value, p.Label, want)
				}
			}
		}
	}
}

func TestWhatAServerRewritesOfACardSaysTheSame(t *testing.T) {
	ours := written("FN:Ada", "TEL;TYPE=CELL,VOICE:1", "item1.URL:x", "item1.X-ABLabel:Blog", "CATEGORIES:a,b")
	theirs := written("PRODID:server", "REV:20260101T000000Z", "item7.X-ABLABEL:Blog", "item7.URL:x", "CATEGORIES:b", "CATEGORIES:a", "TEL;TYPE=voice;TYPE=cell:1", "FN:Ada")
	if !(Rules{}).Same(ours, theirs) {
		t.Error("another card")
	}
	if (Rules{}).Same(ours, written("FN:Ada", "TEL;TYPE=CELL,VOICE:1", "item1.URL:x", "item1.X-ABLabel:Shop", "CATEGORIES:a,b")) {
		t.Error("a label says nothing")
	}
}

func TestACopyIsACardOfItsOwn(t *testing.T) {
	got := Rules{}.Copy(written("FN:Ada", "X-OTHER:kept"), "u2")
	cards, err := Read([]byte(got.Data))
	if err != nil || len(cards) != 1 || cards[0].UID != "u2" || cards[0].FullName != "Ada" || !strings.Contains(got.Data, "X-OTHER:kept") {
		t.Fatalf("%+v, %v\n%s", cards, err, got.Data)
	}
}

func TestAMergedCardIsWrittenAsTheServerHadIt(t *testing.T) {
	const base = "begin:vcard\nversion:3.0\nfn:Ada\nx-odd;x=\"a,b\":kept \nend:vcard\n"
	local, remote := strings.Replace(base, "fn:Ada\n", "fn:Ada\nTITLE:Analyst\n", 1), strings.Replace(base, "version", "note:folded\n  here\nversion", 1)
	got, ok := Rules{}.Merge(itemsync.Content{Data: base}, itemsync.Content{Data: local}, itemsync.Content{Data: remote})
	if want := strings.Replace(remote, "end:", "TITLE:Analyst\nend:", 1); !ok || got.Data != want {
		t.Errorf("merged %v it is\n%q, want\n%q", ok, got.Data, want)
	}
}
