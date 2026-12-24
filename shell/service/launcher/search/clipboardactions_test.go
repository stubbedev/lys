package search

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

func clipRows(t *testing.T, text string, ok bool, env Env, home string) (*ClipboardActions, []Entry) {
	t.Helper()
	c := NewClipboardActions(ClipboardActionsDeps{
		Newest: func() (string, bool) { return text, ok }, Home: home, Env: env,
		Converts: []Answerer{NewColors(nil), NewTimestamps(func() time.Time { return time.Unix(0, 0).UTC() })},
	})
	var rows []Entry
	c.Load(context.Background(), func(e []Entry) { rows = e })
	return c, rows
}

func TestTheNewestClipboardEntryOffersItsObviousAction(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "report.pdf"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"https://example.org/a?b=c": shelllocale.T("launcher-clip-open-link"),
		"ada@example.org":           shelllocale.T("launcher-clip-write-to", i18n.Str("address", "ada@example.org")),
		"+45 12 34 56 78":           shelllocale.T("launcher-clip-call", i18n.Str("number", "+4512345678")),
		"(555) 123-4567":            shelllocale.T("launcher-clip-call", i18n.Str("number", "5551234567")),
		"~/report.pdf":              shelllocale.T("launcher-clip-open-path", i18n.Str("name", "report.pdf")),
		"#ff8800":                   shelllocale.T("launcher-clip-convert"),
		"1700000000":                shelllocale.T("launcher-clip-convert"),
		"2026-12-24T10:00":          shelllocale.T("launcher-clip-convert"),
	} {
		c, rows := clipRows(t, "  "+text+"\n", true, Env{}, home)
		if len(rows) != 1 || rows[0].Title != want || !c.Suggests(&rows[0]) {
			t.Errorf("%q offers %q, want %q suggested", text, entryTitles(rows), want)
		}
	}
}

func TestAClipboardEntryOfNoKindOrNoTextOffersNothing(t *testing.T) {
	for _, text := range []string{"", "hello world", "ftp://host/x", "2026-12-24", "12345", "/no/such/file", "a\nb", "Ada <ada@example.org>"} {
		if _, rows := clipRows(t, text, true, Env{}, t.TempDir()); len(rows) != 0 {
			t.Errorf("%q offers %q", text, entryTitles(rows))
		}
	}
	if _, rows := clipRows(t, "https://example.org", false, Env{}, ""); len(rows) != 0 {
		t.Errorf("an entry that is no text offers %q", entryTitles(rows))
	}
}

func TestTheClipboardsRowsActAndSayWhenTheirTargetIsGone(t *testing.T) {
	var opened []string
	env := Env{Open: func(target string) error { opened = append(opened, target); return nil }}
	c, rows := clipRows(t, "ada@example.org", true, env, "")
	if o := c.Actions(rows[0])[0].Run(context.Background()); o != (Close{}) || !slices.Equal(opened, []string{"mailto:ada@example.org"}) {
		t.Errorf("writing gave %#v, opened %q", o, opened)
	}
	c, rows = clipRows(t, "#ff8800", true, env, "")
	if o := c.Actions(rows[0])[0].Run(context.Background()); o != (SetQuery{Text: "#ff8800"}) {
		t.Errorf("Convert gave %#v, want the value searched for its answers", o)
	}
	home := t.TempDir()
	path := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c, rows = clipRows(t, path, true, env, home)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Actions(rows[0])[0].Run(context.Background()).(Failed); !ok {
		t.Error("opening a path removed since the panel opened did not say so")
	}
}
