package search

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

var snippetClock = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

func snippetFillAt(clipboard ClipboardText, args map[string]string) *snippetFill {
	return &snippetFill{now: snippetClock, clipboard: clipboard, random: bytes.NewReader(make([]byte, 64)), args: args}
}

func clipboardHolding(text string) ClipboardText {
	return func() (string, bool) { return text, true }
}

func TestSnippetPlaceholdersAreFilledAsItIsUsed(t *testing.T) {
	for text, want := range map[string]string{
		"plain text":                            "plain text",
		"Hi {clipboard}!":                       "Hi Ada!",
		"{date:%Y-%m-%d}":                       "2026-12-15",
		"{date:%Y-%m-%d +3d}":                   "2026-12-18",
		"{date:%Y-%m-%d -1w}":                   "2026-12-08",
		"{date:%d %b %Y +1M}":                   "15 Jan 2027",
		"{date:%H:%M +90m}":                     "11:00",
		"{date:%Y +1y}":                         "2027",
		"{date:%d %b}":                          "15 Dec",
		"{date}":                                shelllocale.Desktop().Date(snippetClock),
		"{date +1d}":                            shelllocale.Desktop().Date(snippetClock.AddDate(0, 0, 1)),
		"{time}":                                shelllocale.Desktop().Time(snippetClock),
		"{uuid}":                                "00000000-0000-4000-8000-000000000000",
		"Dear {argument:name}, {argument:name}": "Dear Grace, Grace",
		"func() { return {clipboard} }":         "func() { return Ada }",
		"{{clipboard}}":                         "{Ada}",
		"{unknown} and {date":                   "{unknown} and {date",
	} {
		tmpl, err := parseSnippet(text)
		if err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		got, err := tmpl.fill(snippetFillAt(clipboardHolding("Ada"), map[string]string{"name": "Grace"}))
		if err != nil || got.Text != want || got.CaretBack != 0 {
			t.Errorf("%q filled %+v, %v, want %q", text, got, err, want)
		}
	}
}

func TestTheCaretIsLeftAtTheCursorCountedInCharacters(t *testing.T) {
	for text, want := range map[string]Type{
		"<b>{cursor}</b> 🧑‍🚀": {Text: "<b></b> 🧑‍🚀", CaretBack: 6},
		"{cursor}a नोट":       {Text: "a नोट", CaretBack: 4},
		"{cursor}a😀क":         {Text: "a😀क", CaretBack: 3},
		"{cursor}क्ष":         {Text: "क्ष", CaretBack: 1},
		"a नोट{cursor}":       {Text: "a नोट"},
	} {
		tmpl, err := parseSnippet(text)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := tmpl.fill(snippetFillAt(nil, nil)); err != nil || got.Text != want.Text || got.CaretBack != want.CaretBack {
			t.Errorf("%q filled %+v, %v, want %+v", text, got, err, want)
		}
	}
}

func TestAPlaceholderWrittenWronglyIsAnError(t *testing.T) {
	for _, text := range []string{
		"{clipboard:x}", "{uuid now}", "{date:}", "{date +3x}", "{date:%Q}", "{date 3d}", "{argument}", "{argument: }",
		"{cursor} and {cursor}", "{time:%H ++3d}",
	} {
		if _, err := parseSnippet(text); err == nil {
			t.Errorf("%q parsed", text)
		}
	}
}

func TestAPlaceholderWithNothingToFillItFails(t *testing.T) {
	for text, fill := range map[string]*snippetFill{
		"{clipboard}":        {now: snippetClock},
		"{uuid}":             {now: snippetClock},
		"{argument:name}":    {now: snippetClock, args: map[string]string{}},
		"{clipboard} again!": {now: snippetClock, clipboard: func() (string, bool) { return "", false }},
	} {
		tmpl, err := parseSnippet(text)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := tmpl.fill(fill); err == nil {
			t.Errorf("%q filled %q with nothing to fill it", text, got.Text)
		}
	}
}

func testSnippets(snippets ...config.LauncherSnippet) *Snippets {
	return NewSnippets(SnippetsDeps{
		Snippets: snippets, Previews: true, Clipboard: clipboardHolding("Ada"),
		Now: func() time.Time { return snippetClock }, Random: bytes.NewReader(make([]byte, 64)),
	})
}

func TestASnippetIsFoundByItsFolderAndPastedFilled(t *testing.T) {
	p := testSnippets(config.LauncherSnippet{Name: "Signature", Text: "Regards,\n{clipboard}{cursor}", Keyword: "sig", Folder: "Mail"})
	rows := loaded(t, p)
	if len(rows) != 1 || !strings.Contains(rows[0].Keywords, "Mail") || !strings.HasPrefix(rows[0].Subtitle, "Mail") || rows[0].Preview.Text == "" {
		t.Fatalf("rows %+v", rows)
	}
	o, ok := actionTitled(t, p.Actions(rows[0]), shelllocale.T("launcher-action-paste")).Run(context.Background()).(Type)
	if !ok || o.Text != "Regards,\nAda" || o.CaretBack != 0 {
		t.Errorf("Paste gave %#v", o)
	}
	if c, ok := actionTitled(t, p.Actions(rows[0]), shelllocale.T("launcher-action-copy")).Run(context.Background()).(Copy); !ok || c.Text != "Regards,\nAda" {
		t.Errorf("Copy gave %#v", c)
	}
}

func TestASnippetAsksForItsArgumentsInTurnThenPastes(t *testing.T) {
	p := testSnippets(config.LauncherSnippet{Name: "Greeting", Text: "Hi {argument:first} {argument:last}, {argument:first}"})
	row := loaded(t, p)[0]
	push, ok := p.Actions(row)[0].Run(context.Background()).(Push)
	if !ok || push.Level.Placeholder != "first" {
		t.Fatalf("Paste gave %#v, want the first argument asked for", push)
	}
	next, ok := push.Level.Submit(context.Background(), "Ada").(Replace)
	if !ok || next.Level.Placeholder != "last" {
		t.Fatalf("the first argument gave %#v, want the second asked for", next)
	}
	if o, ok := next.Level.Submit(context.Background(), "Lovelace").(Type); !ok || o.Text != "Hi Ada Lovelace, Ada" {
		t.Errorf("the last argument gave %#v", o)
	}
	if again, ok := push.Level.Submit(context.Background(), "Grace").(Replace); !ok || again.Level.Placeholder != "last" {
		t.Errorf("a field asked again gave %#v", again)
	}
}

func TestASnippetWrittenWronglySaysSoWhenUsed(t *testing.T) {
	p := testSnippets(config.LauncherSnippet{Name: "Broken", Text: "{date:%Q}"})
	row := loaded(t, p)[0]
	for _, a := range p.Actions(row) {
		f, ok := a.Run(context.Background()).(Failed)
		if !ok || f.Summary != shelllocale.T("launcher-snippet-unusable", i18n.Str("name", "Broken")) || f.Err == nil {
			t.Errorf("%s gave %#v", a.Title, f)
		}
	}
}

func TestASnippetWithNoClipboardTextFailsRatherThanPastingAHole(t *testing.T) {
	p := NewSnippets(SnippetsDeps{
		Snippets: []config.LauncherSnippet{{Name: "Quote", Text: "> {clipboard}"}},
		Now:      func() time.Time { return snippetClock },
	})
	if _, ok := p.Actions(loaded(t, p)[0])[0].Run(context.Background()).(Failed); !ok {
		t.Error("a snippet whose clipboard is missing did not fail")
	}
}
