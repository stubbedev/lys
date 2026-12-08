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
	m, ok := v.(plist.Dict)
	if !ok {
		t.Fatalf("the top object is %T, want a dictionary", v)
	}
	want := sample()
	want["uid"] = plist.UID(3)
	want["inner"] = plist.Dict{{Key: "deep", Value: "value"}}
	for k, w := range want {
		if got, _ := m.Get(k); !reflect.DeepEqual(got, w) {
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
		v, err := plist.Parse(b)
		if err != nil {
			return
		}
		out, err := plist.MarshalXML(v, 1<<20)
		if err != nil {
			if !errors.Is(err, plist.ErrInvalid) && !errors.Is(err, plist.ErrTooLarge) {
				t.Fatalf("writing a parsed list failed outside the defined errors: %v", err)
			}
			return
		}
		if _, err := plist.ParseXML(out); err != nil {
			t.Fatalf("the XML written does not read back: %v\n%s", err, out)
		}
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
	want := plist.Dict{
		{"URL", "https://example.com/a?b=1&c=2"},
		{"count", int64(-42)},
		{"big", int64(-1)},
		{"ratio", 0.5},
		{"on", true},
		{"off", false},
		{"when", time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)},
		{"blob", []byte("hello")},
		{"list", []any{"a", plist.Dict{}}},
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
		"past 64 bits":  `<plist><integer>18446744073709551616</integer></plist>`,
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

// A property list's values write as XML that reads back as them, as
// Apple's tools write it: tab indented, keys in order, data in base64
// lines, a UID as its CF$UID, reals by their shortest decimal.
func TestAPropertyListWritesAsXMLThatReadsBack(t *testing.T) {
	v := plist.Dict{
		{"a", plist.Dict{}},
		{"b", []any{"x<y & z", int64(-7), 0.25, true, false, []byte("hello"), time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)}},
		{"c", []any{}},
		{"uid", plist.UID(3)},
	}
	out, err := plist.MarshalXML(v, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	want := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>a</key>
	<dict/>
	<key>b</key>
	<array>
		<string>x&lt;y &amp; z</string>
		<integer>-7</integer>
		<real>0.25</real>
		<true/>
		<false/>
		<data>
		aGVsbG8=
		</data>
		<date>2026-03-02T09:30:00Z</date>
	</array>
	<key>c</key>
	<array/>
	<key>uid</key>
	<dict>
		<key>CF$UID</key>
		<integer>3</integer>
	</dict>
</dict>
</plist>
`
	if string(out) != want {
		t.Errorf("the XML is\n%s\nwant\n%s", out, want)
	}
	back, err := plist.ParseXML(out)
	if err != nil {
		t.Fatal(err)
	}
	v[3].Value = plist.Dict{{"CF$UID", int64(3)}}
	if !reflect.DeepEqual(back, v) {
		t.Errorf("the XML reads back as %#v, want %#v", back, v)
	}
}

// A value whose XML runs past the bound, or holds a null, or a string
// of a character XML 1.0 cannot hold or of no UTF-8, does not write.
func TestAPropertyListThatCannotWriteFails(t *testing.T) {
	big := make([]any, 1000)
	for i := range big {
		big[i] = "some text"
	}
	if _, err := plist.MarshalXML(big, 4096); !errors.Is(err, plist.ErrTooLarge) {
		t.Errorf("a list past the bound = %v, want ErrTooLarge", err)
	}
	if _, err := plist.MarshalXML(plist.Dict{{"x", nil}}, 4096); !errors.Is(err, plist.ErrInvalid) {
		t.Errorf("a null = %v, want ErrInvalid", err)
	}
	for _, bad := range []string{"a\x00b", "\x1b[0m", "caf\xe9", "\uFFFE"} {
		for name, v := range map[string]any{"value": plist.Dict{{"x", bad}}, "key": plist.Dict{{bad, "x"}}} {
			if _, err := plist.MarshalXML(v, 4096); !errors.Is(err, plist.ErrInvalid) {
				t.Errorf("a %s of %q = %v, want ErrInvalid", name, bad, err)
			}
		}
	}
}

// A dictionary keeps its file's order, binary or XML, and is written in
// it, not sorted; a key a file repeats is kept each time, the first
// found by Get.
func TestADictionaryKeepsItsFilesOrder(t *testing.T) {
	d := plist.Dict{{"zebra", int64(1)}, {"apple", int64(2)}, {"mango", plist.Dict{{"z", true}, {"a", false}}}, {"apple", int64(3)}}
	v, err := plist.Parse(plisttest.Binary(d))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v, d) {
		t.Errorf("the binary list reads %#v, want %#v", v, d)
	}
	if got, ok := v.(plist.Dict).Get("apple"); !ok || got != int64(2) {
		t.Errorf("Get finds %v, %v, want the first apple, 2", got, ok)
	}
	out, err := plist.MarshalXML(v, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	at := func(key string) int { return strings.Index(s, "<key>"+key+"</key>") }
	if at("zebra") > at("apple") || at("apple") > at("mango") || at("z") > at("a") {
		t.Errorf("the XML is written out of order:\n%s", s)
	}
	back, err := plist.ParseXML(out)
	if err != nil || !reflect.DeepEqual(back, d) {
		t.Errorf("the XML reads back as %#v, %v, want %#v", back, err, d)
	}
}
