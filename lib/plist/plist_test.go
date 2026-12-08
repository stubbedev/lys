package plist_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/plist"
	"github.com/stubbedev/lys/lib/plist/plisttest"
)

// sample is a dictionary of every kind of value a property list holds,
// a nested array and dictionary among them.
func sample() map[string]any {
	return map[string]any{
		"null": nil, "yes": true, "no": false, "count": int64(-7), "big": int64(1) << 40, "ratio": 0.25,
		"when": time.Date(2020, 5, 17, 12, 0, 0, 0, time.UTC), "bytes": []byte{1, 2, 3}, "ascii": "plain",
		"unicode": "Æble €", "uid": plisttest.UID(3), "list": []any{"a", int64(2), []any{true}},
		"inner": map[string]any{"deep": "value"},
	}
}

// A binary property list reads as its values, of every kind, nested.
func TestABinaryPropertyListReadsAsItsValues(t *testing.T) {
	v, err := plist.Parse(plisttest.Binary(sample()))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("the top object is %T, want a dictionary", v)
	}
	want := sample()
	want["uid"] = plist.UID(3)
	for k, w := range want {
		if got := m[k]; !reflect.DeepEqual(got, w) {
			if g, ok := got.(time.Time); ok && g.Equal(w.(time.Time)) {
				continue
			}
			t.Errorf("%s reads %#v, want %#v", k, got, w)
		}
	}
}

// A property list of no header, cut short, of a reference past its
// objects, of a dictionary whose key is no string, or holding itself,
// is invalid.
func TestADamagedPropertyListIsInvalid(t *testing.T) {
	good := plisttest.Binary(map[string]any{"a": []any{"b"}})
	selfish := bytes.Clone(plisttest.Binary([]any{"x"}))
	selfish[9] = 0
	keyed := plisttest.Binary(map[string]any{"a": "b"})
	keyed = bytes.Replace(keyed, []byte{0x51, 'a'}, []byte{0x10, 'a'}, 1)
	far := bytes.Clone(good)
	binary.BigEndian.PutUint64(far[len(far)-16:], 99)
	for name, b := range map[string][]byte{
		"no header":    append([]byte("xplist00"), good[8:]...),
		"cut short":    good[:20],
		"far top":      far,
		"numeric key":  keyed,
		"holds itself": selfish,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := plist.Parse(b); !errors.Is(err, plist.ErrInvalid) {
				t.Errorf("it parses with %v, want invalid", err)
			}
		})
	}
}

// A property list, however damaged, parses or fails.
func FuzzParse(f *testing.F) {
	f.Add(plisttest.Binary(sample()))
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = plist.Parse(b)
	})
}

// An XML property list reads as its values, as a binary one does: a
// dictionary of every kind of value, its doctype and comments passed
// over.
func TestAnXMLPropertyListReadsAsItsValues(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- a comment -->
<plist version="1.0"><dict>
	<key>URL</key><string>https://example.com/a?b=1&amp;c=2</string>
	<key>count</key><integer>-42</integer>
	<key>big</key><integer>18446744073709551615</integer>
	<key>ratio</key><real>0.5</real>
	<key>on</key><true/>
	<key>off</key><false/>
	<key>when</key><date>2026-03-02T09:30:00Z</date>
	<key>blob</key><data>
		aGVs
		bG8=
	</data>
	<key>list</key><array><string>a</string><dict/></array>
</dict></plist>`
	if !plist.IsXML([]byte(doc)) {
		t.Fatal("the XML property list is not told as one")
	}
	v, err := plist.ParseXML([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"URL": "https://example.com/a?b=1&c=2", "count": int64(-42), "big": int64(-1), "ratio": 0.5, "on": true, "off": false,
		"when": time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC), "blob": []byte("hello"), "list": []any{"a", map[string]any{}},
	}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("the list reads %#v, want %#v", v, want)
	}
}

// An XML document that is no property list, or a damaged one, is
// invalid; so is one nested past the bound.
func TestADamagedXMLPropertyListIsInvalid(t *testing.T) {
	for name, doc := range map[string]string{
		"html":          `<html><body/></html>`,
		"a lone key":    `<plist><dict><key>a</key></dict></plist>`,
		"two keys":      `<plist><dict><key>a</key><key>b</key><string/></dict></plist>`,
		"a bad integer": `<plist><integer>ten</integer></plist>`,
		"a bad date":    `<plist><date>yesterday</date></plist>`,
		"bad data":      `<plist><data>!!!</data></plist>`,
		"an unknown":    `<plist><color>red</color></plist>`,
		"cut short":     `<plist><array><string>a`,
		"deep":          `<plist>` + strings.Repeat("<array>", 600),
	} {
		if _, err := plist.ParseXML([]byte(doc)); !errors.Is(err, plist.ErrInvalid) {
			t.Errorf("%s: %v, want plist.ErrInvalid", name, err)
		}
	}
	if plist.IsXML([]byte(`<?xml version="1.0"?><html/>`)) || plist.IsXML([]byte("bplist00")) {
		t.Error("a file that is no XML property list is told as one")
	}
}

func FuzzParseXML(f *testing.F) {
	f.Add([]byte(`<plist><dict><key>URL</key><string>https://example.com</string></dict></plist>`))
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = plist.ParseXML(b)
	})
}
