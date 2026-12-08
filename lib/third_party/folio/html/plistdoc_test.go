package html

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/plist"
	"github.com/stubbedev/lys/lib/plist/plisttest"
)

// A binary property list shows as its XML, as Apple's tools write it:
// every key and value, in order, its tags highlighted; an XML one shows
// its own text, even where it does not parse as a property list.
func TestAPropertyListShowsAsItsXML(t *testing.T) {
	d, err := Load(plisttest.Binary(map[string]any{"Name": "Notes", "Count": int64(3), "Tags": []any{"a", "b"}}))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Kind() != KindPropertyList {
		t.Fatalf("the list opens as %v, want a property list", d.Kind())
	}
	plain, _ := pageText(t, d, 0)
	readsInOrder(t, plain, `<?xml version="1.0" encoding="UTF-8"?>`, "<plist version=\"1.0\">", "<dict>",
		"<key>Count</key>", "<integer>3</integer>", "<key>Name</key>", "<string>Notes</string>",
		"<key>Tags</key>", "<array>", "<string>a</string>", "<string>b</string>", "</array>", "</dict>", "</plist>")
	page, err := d.Read(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `<span style="color:`+xmlTagColour+`">&lt;key&gt;</span>`) ||
		!strings.Contains(string(page), `<span style="color:`+xmlNoteColour+`">&lt;?xml`) {
		t.Errorf("the page's markup %q does not highlight the tags and the declaration", page)
	}
	damaged := `<?xml version="1.0"?><plist version="1.0"><dict><key>Name</key><string>cut`
	x, err := Load([]byte(damaged))
	if err != nil || x.Kind() != KindPropertyList {
		t.Fatalf("a damaged XML list opens as %v, %v, want a property list", x, err)
	}
	if plain, _ := pageText(t, x, 0); !strings.Contains(plain, "<string>cut") {
		t.Errorf("the damaged list reads %q, want its own text", plain)
	}
}

// A binary property list holding a null, which XML has no form for, and
// an XML one that is no UTF-8 text, do not open.
func TestAPropertyListOfNoXMLDoesNotOpen(t *testing.T) {
	if _, err := Load(plisttest.Binary(map[string]any{"Name": nil})); !errors.Is(err, ErrInvalid) {
		t.Errorf("a list of a null opens with %v, want invalid", err)
	}
	if _, err := Load([]byte("<plist version=\"1.0\"><string>caf\xe9</string></plist>")); !errors.Is(err, ErrInvalid) {
		t.Errorf("an XML list of no UTF-8 opens with %v, want invalid", err)
	}
}

func FuzzPropertyList(f *testing.F) {
	f.Add(plisttest.Binary(map[string]any{"Name": "Notes", "Count": int64(3), "Tags": []any{"a", []byte{1}}}))
	f.Add([]byte(`<plist version="1.0"><dict><key>a</key><real>0.5</real></dict></plist>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		if p, err := d.Page(0); err == nil {
			_, _ = p.ImageDPI(24)
		}
	})
}

// A binary property list's XML keeps its dictionaries' order, as the
// file holds it, not sorted.
func TestAPropertyListKeepsItsKeysOrder(t *testing.T) {
	d, err := Load(plisttest.Binary(plist.Dict{{Key: "Zebra", Value: int64(1)}, {Key: "Apple", Value: int64(2)}}))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	plain, _ := pageText(t, d, 0)
	readsInOrder(t, plain, "<key>Zebra</key>", "<key>Apple</key>")
}
