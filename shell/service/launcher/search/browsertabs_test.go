package search

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// The Firefox fixture is the reference LZ4 (python-lz4 over liblz4)
// compressing firefox-recovery.json as one block, behind the mozLz4
// header: literals, matches and a match overlapping its own output.
func TestAMozLz4FileDecodesToItsJSON(t *testing.T) {
	raw := readFixture(t, "firefox-recovery.jsonlz4")
	got, err := decodeMozLz4(raw)
	if err != nil {
		t.Fatal(err)
	}
	if want := readFixture(t, "firefox-recovery.json"); !bytes.Equal(got, want) {
		t.Errorf("decoded %q,\nwant %q", got, want)
	}
}

func TestACorruptLz4BlockIsRefused(t *testing.T) {
	raw := readFixture(t, "firefox-recovery.jsonlz4")
	header := len(mozLz4Magic) + 4
	for name, bad := range map[string][]byte{
		"no magic":         append([]byte("mozLz41\x00"), raw[8:]...),
		"short":            raw[:header-1],
		"cut block":        raw[:len(raw)-10],
		"size too large":   withSize(raw, uint32(len(readFixture(t, "firefox-recovery.json"))+1)),
		"size beyond cap":  withSize(raw, mozLz4MaxSize+1),
		"offset zero":      append(raw[:header:header], 0x10, 'a', 0x00, 0x00, 0x00),
		"offset past data": append(raw[:header:header], 0x10, 'a', 0x05, 0x00, 0x00),
	} {
		if _, err := decodeMozLz4(bad); err == nil {
			t.Errorf("%s: decoded", name)
		}
	}
}

func withSize(raw []byte, size uint32) []byte {
	out := slices.Clone(raw)
	binary.LittleEndian.PutUint32(out[len(mozLz4Magic):], size)
	return out
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAFirefoxSessionListsEachTabAtItsCurrentPage(t *testing.T) {
	tabs, err := parseFirefoxSession(readFixture(t, "firefox-recovery.jsonlz4"))
	if err != nil {
		t.Fatal(err)
	}
	want := []browserTab{
		{page: browserPage{url: "https://example.org/docs", title: "Docs [draft]"}, window: 0},
		{page: browserPage{url: "https://news.example.org/", title: "News"}, window: 0, selected: true},
		{page: browserPage{url: "about:blank"}, window: 0},
		{page: browserPage{url: "https://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.example.org/", title: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, window: 1, selected: true},
	}
	if !slices.Equal(tabs, want) {
		t.Errorf("tabs %+v,\nwant %+v", tabs, want)
	}
}

// The Chromium fixture is the session a headless Chromium 158 wrote
// with one tab open on a page of a local server.
func TestARealChromiumSessionListsItsTab(t *testing.T) {
	tabs, err := parseChromiumSession(readFixture(t, "chromium-session"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tabs) != 1 || tabs[0].page.url != "http://127.0.0.1:38917/docs.html" || !tabs[0].selected {
		t.Errorf("tabs %+v, want the one page, selected", tabs)
	}
}

// snss builds a session file of commands, as SessionCommand writes them.
type snss struct{ bytes.Buffer }

func newSNSS() *snss {
	s := &snss{}
	s.WriteString(snssSignature)
	s.ints(snssVersionMarker)
	return s
}

func (s *snss) ints(v ...int32) {
	for _, n := range v {
		_ = binary.Write(&s.Buffer, binary.LittleEndian, n)
	}
}

func (s *snss) command(id byte, payload []byte) {
	_ = binary.Write(&s.Buffer, binary.LittleEndian, uint16(len(payload)+1))
	s.WriteByte(id)
	s.Write(payload)
}

func (s *snss) ids(id byte, v ...int32) {
	var b bytes.Buffer
	for _, n := range v {
		_ = binary.Write(&b, binary.LittleEndian, n)
	}
	s.command(id, b.Bytes())
}

func (s *snss) navigation(tab, index int32, url, title string) {
	var p bytes.Buffer
	put := func(v any) { _ = binary.Write(&p, binary.LittleEndian, v) }
	pad := func() {
		for p.Len()%4 != 0 {
			p.WriteByte(0)
		}
	}
	put(tab)
	put(index)
	put(int32(len(url)))
	p.WriteString(url)
	pad()
	units := utf16.Encode([]rune(title))
	put(int32(len(units)))
	put(units)
	pad()
	put(int32(0))
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, uint32(p.Len()))
	b.Write(p.Bytes())
	s.command(snssUpdateTabNavigation, b.Bytes())
}

func TestAChromiumSessionFollowsItsCommands(t *testing.T) {
	s := newSNSS()
	s.ids(snssSetTabWindow, 1, 10)
	s.ids(snssSetTabWindow, 1, 11)
	s.ids(snssSetTabWindow, 1, 12)
	s.ids(snssSetTabWindow, 2, 20)
	s.ids(snssSetTabIndexInWindow, 10, 1)
	s.ids(snssSetTabIndexInWindow, 11, 0)
	s.ids(snssSetTabIndexInWindow, 12, 2)
	s.navigation(10, 0, "https://a.example/old", "Old")
	s.navigation(10, 1, "https://a.example/now", "Now ✓")
	s.ids(snssSetSelectedNavigationIndex, 10, 1)
	s.navigation(11, 0, "https://b.example/", "B")
	s.navigation(12, 0, "https://closed.example/", "Closed")
	s.ids(snssTabClosed, 12, 0, 0)
	s.navigation(20, 0, "https://gone.example/", "Gone")
	s.ids(snssWindowClosed, 2, 0, 0)
	s.ids(snssSetSelectedTabInIndex, 1, 1)
	s.navigation(11, 1, "https://b.example/2", "B2")
	s.navigation(11, 2, "https://b.example/3", "B3")
	s.ids(snssSetSelectedNavigationIndex, 11, 2)
	s.ids(snssTabNavigationPathPruned, 11, 0, 2)
	s.command(255, []byte{0})
	tabs, err := parseChromiumSession(s.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	want := []browserTab{
		{page: browserPage{url: "https://b.example/3", title: "B3"}, window: 1},
		{page: browserPage{url: "https://a.example/now", title: "Now ✓"}, window: 1, selected: true},
	}
	if !slices.Equal(tabs, want) {
		t.Errorf("tabs %+v,\nwant %+v", tabs, want)
	}
}

func TestACorruptOrEncryptedChromiumSessionIsRefused(t *testing.T) {
	encrypted := newSNSS()
	binary.LittleEndian.PutUint32(encrypted.Bytes()[4:], 5)
	cut := newSNSS()
	cut.navigation(1, 0, "https://a.example/", "A")
	short := newSNSS()
	short.command(snssSetTabWindow, []byte{1, 0, 0})
	for name, raw := range map[string][]byte{
		"not one":   []byte("SQLite format 3\x00"),
		"encrypted": encrypted.Bytes(),
		"cut":       cut.Bytes()[:cut.Len()-3],
		"short":     short.Bytes(),
	} {
		if tabs, err := parseChromiumSession(raw); err == nil {
			t.Errorf("%s: parsed to %+v", name, tabs)
		}
	}
}

func TestTheNewestChromiumSessionFileIsRead(t *testing.T) {
	profile := t.TempDir()
	if got, err := chromiumSessionFile(profile); err != nil || got != filepath.Join(profile, chromiumLegacy) {
		t.Errorf("without a Sessions directory: %q, %v", got, err)
	}
	dir := filepath.Join(profile, chromiumSessions)
	for _, name := range []string{"Session_900", "Session_13400", "Tabs_99999", "Session_x"} {
		writeFile(t, filepath.Join(dir, name), "")
	}
	if got, err := chromiumSessionFile(profile); err != nil || got != filepath.Join(dir, "Session_13400") {
		t.Errorf("the newest: %q, %v", got, err)
	}
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// tabsHome is a home with a Firefox profile holding the fixture's
// session and a Chromium profile holding the commands of s.
func tabsHome(t *testing.T, s *snss) (*BrowserIndex, string) {
	t.Helper()
	home := t.TempDir()
	config := filepath.Join(home, ".config")
	firefox := filepath.Join(home, ".mozilla", "firefox", "p.default", firefoxSession)
	writeFile(t, firefox, string(readFixture(t, "firefox-recovery.jsonlz4")))
	writeFile(t, filepath.Join(config, "chromium", "Default", chromiumSessions, "Session_1"), s.String())
	return NewBrowserIndex(home, config, t.TempDir()), firefox
}

func oneChromiumTab() *snss {
	s := newSNSS()
	s.ids(snssSetTabWindow, 1, 10)
	s.navigation(10, 0, "https://chromium.example/", "Chromium page")
	return s
}

func tabRows(t *testing.T, p *BrowserTabs) []Entry {
	t.Helper()
	var rows []Entry
	p.Load(context.Background(), func(e []Entry) { rows = e })
	return rows
}

func TestBrowserTabsListOnlyTheBrowsersWithAWindow(t *testing.T) {
	index, _ := tabsHome(t, oneChromiumTab())
	windows := &fakeWindows{list: []modes.WindowInfo{{ID: "ff", Class: "firefox", Title: "News — Mozilla Firefox"}}}
	rows := tabRows(t, NewBrowserTabs(Env{}, index, windows))
	if got := fallbackTitles(rows); !slices.Equal(got, []string{"Docs [draft]", "News", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}) {
		t.Errorf("Firefox's tabs %q: about:blank and Chromium's, without a window, are left out", got)
	}
	windows.list = append(windows.list, modes.WindowInfo{ID: "ch", Class: "Chromium-browser"})
	if got := fallbackTitles(tabRows(t, NewBrowserTabs(Env{}, index, windows))); !slices.Contains(got, "Chromium page") {
		t.Errorf("Chromium's tab missing from %q once it has a window", got)
	}
	windows.list = nil
	if got := tabRows(t, NewBrowserTabs(Env{}, index, windows)); len(got) != 0 {
		t.Errorf("tabs %q with no browser running", fallbackTitles(got))
	}
}

func TestShowingATabFocusesTheWindowShowingItAndCopiesItsURL(t *testing.T) {
	index, _ := tabsHome(t, oneChromiumTab())
	windows := &fakeWindows{list: []modes.WindowInfo{
		{ID: "older", Class: "firefox", Title: "Docs [draft] — Mozilla Firefox", FocusOrder: 2},
		{ID: "newer", Class: "firefox", Title: "Other — Mozilla Firefox", FocusOrder: 1},
	}}
	p := NewBrowserTabs(Env{}, index, windows)
	rows := tabRows(t, p)
	docs := rows[slices.IndexFunc(rows, func(e Entry) bool { return e.Title == "Docs [draft]" })]
	news := rows[slices.IndexFunc(rows, func(e Entry) bool { return e.Title == "News" })]
	if got := actionTitles(p.Actions(docs)); !slices.Equal(got, []string{shelllocale.T("launcher-action-show-tab"), shelllocale.T("launcher-action-copy-url"), shelllocale.T("launcher-action-copy-markdown-link")}) {
		t.Errorf("actions %q", got)
	}
	if o := p.Actions(docs)[0].Run(context.Background()); o != (Copy{Text: "https://example.org/docs"}) || !slices.Equal(windows.focused, []string{"older"}) {
		t.Errorf("show = %#v, focused %v: want the window whose title names the tab", o, windows.focused)
	}
	if o := p.Actions(news)[0].Run(context.Background()); o != (Copy{Text: "https://news.example.org/"}) || windows.focused[1] != "newer" {
		t.Errorf("show = %#v, focused %v: want the browser's newest window", o, windows.focused)
	}
	if o := p.Actions(docs)[2].Run(context.Background()); o != (Copy{Text: `[Docs \[draft\]](https://example.org/docs)`}) {
		t.Errorf("markdown link %#v", o)
	}
}

func TestATabClosedOrABrowserQuitSinceItWasListedSaysSo(t *testing.T) {
	index, firefox := tabsHome(t, oneChromiumTab())
	windows := &fakeWindows{list: []modes.WindowInfo{{ID: "ff", Class: "firefox"}}}
	p := NewBrowserTabs(Env{}, index, windows)
	rows := tabRows(t, p)
	windows.list = nil
	o, ok := p.Actions(rows[0])[0].Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-tab-browser-gone", i18n.Str("tab", "Docs [draft]")) {
		t.Errorf("a browser without a window: %#v", o)
	}
	windows.list = []modes.WindowInfo{{ID: "ff", Class: "firefox"}}
	writeFile(t, firefox, "")
	o, ok = p.Actions(rows[0])[0].Run(context.Background()).(Failed)
	if !ok || o.Err == nil {
		t.Errorf("a session that no longer reads: %#v", o)
	}
	if err := os.Remove(firefox); err != nil {
		t.Fatal(err)
	}
	o, ok = p.Actions(rows[0])[0].Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-tab-gone", i18n.Str("tab", "Docs [draft]")) || len(windows.focused) != 0 {
		t.Errorf("a tab closed since: %#v, focused %v", o, windows.focused)
	}
}

func TestOpenInAnotherBrowserOffersTheOthers(t *testing.T) {
	index, _ := tabsHome(t, oneChromiumTab())
	var asked []string
	opened := ""
	env := Env{URLAppsBesides: func(link, besides string) ([]FileApp, error) {
		asked = append(asked, link, besides)
		if besides == "chromium" {
			return nil, errors.New("no apps database")
		}
		return []FileApp{{Name: "Chromium", Open: func() error { opened = link; return nil }}}, nil
	}}
	windows := &fakeWindows{list: []modes.WindowInfo{{ID: "ff", Class: "firefox"}, {ID: "ch", Class: "chromium"}}}
	p := NewBrowserTabs(env, index, windows)
	rows := tabRows(t, p)
	docs := rows[slices.IndexFunc(rows, func(e Entry) bool { return e.Title == "Docs [draft]" })]
	push, ok := runAction(t, p.Actions(docs), shelllocale.T("launcher-action-open-other-browser")).(Push)
	if !ok || !slices.Equal(asked, []string{"https://example.org/docs", "firefox"}) {
		t.Fatalf("open in another browser = %#v, asked %q", push, asked)
	}
	var apps []Entry
	push.Level.Providers[0].(Loader).Load(context.Background(), func(e []Entry) { apps = e })
	closes(t, apps[0].Data.(Action).Run(context.Background()))
	if opened != "https://example.org/docs" {
		t.Errorf("opened %q", opened)
	}
	chromium := rows[slices.IndexFunc(rows, func(e Entry) bool { return e.Title == "Chromium page" })]
	if _, ok := runAction(t, p.Actions(chromium), shelllocale.T("launcher-action-open-other-browser")).(Failed); !ok {
		t.Error("a list of apps that cannot be read did not say so")
	}
}
