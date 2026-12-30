package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/undoing/undoingtest"
)

// selecting reads sel, or fails with err.
func selecting(sel Selected, err error) PrimarySelection {
	return func(context.Context) (Selected, error) { return sel, err }
}

// fakeFileOps records what it was asked to do.
type fakeFileOps struct{ did []string }

func (f *fakeFileOps) Move(_ context.Context, paths []string, dir string) error {
	f.did = append(f.did, "move "+strings.Join(paths, ",")+" "+dir)
	return nil
}

func (f *fakeFileOps) Copy(_ context.Context, paths []string, dir string) error {
	f.did = append(f.did, "copy "+strings.Join(paths, ",")+" "+dir)
	return nil
}

func (f *fakeFileOps) Trash(_ context.Context, paths []string) error {
	f.did = append(f.did, "trash "+strings.Join(paths, ","))
	return nil
}

func (f *fakeFileOps) Compress(_ context.Context, paths []string) (string, error) {
	f.did = append(f.did, "compress "+strings.Join(paths, ","))
	return "", nil
}

func TestSelectedTextOffersWhatCanBeDoneWithText(t *testing.T) {
	store := newNoteStore(t)
	var opened []string
	var offers undoingtest.Offers
	s := NewSelection(SelectionDeps{
		Read: selecting(SelectedText("  hello world  "), nil), Env: Env{Open: func(target string) error { opened = append(opened, target); return nil }, Undo: offers.Offer},
		Web: NewWeb("DuckDuckGo", "https://duckduckgo.com/?q={query}"), Notes: store,
	})
	rows := loaded(t, s)
	if len(rows) != 1 || rows[0].Title != "hello world" || rows[0].LargeType != "hello world" {
		t.Fatalf("rows %+v", rows)
	}
	actions := s.Actions(rows[0])
	want := []string{
		shelllocale.T("launcher-web-search", i18n.Str("engine", "DuckDuckGo"), i18n.Str("query", "hello world")),
		shelllocale.T("launcher-selection-transform"), shelllocale.T("launcher-note-save"), shelllocale.T("launcher-action-copy"),
	}
	if got := actionTitles(actions); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	closes(t, actions[0].Run(context.Background()))
	if !slices.Equal(opened, []string{"https://duckduckgo.com/?q=hello+world"}) {
		t.Errorf("opened %q", opened)
	}
	push, ok := actions[1].Run(context.Background()).(Push)
	if !ok {
		t.Fatalf("Copy Transformed gave %#v", push)
	}
	if got := answerTitles(loaded(t, push.Level.Providers[0].(Loader))); !slices.Contains(got, "HELLO WORLD") || !slices.Contains(got, "hello_world") {
		t.Errorf("transforms %q", got)
	}
	closes(t, actions[2].Run(context.Background()))
	if _, text := noteStored(t, store); text != "hello world\n" {
		t.Errorf("the note holds %q", text)
	}
	if got := offers.Said(); len(got) != 1 {
		t.Errorf("the note is offered to be undone %d times, want once", len(got))
	}
}

func TestSelectedTextCanBeSentByMailWithItsBodyAndOffersNothingWithoutMail(t *testing.T) {
	f := newFakeMail(t)
	m := mailOf(f, new([]string))
	s := NewSelection(SelectionDeps{Read: selecting(SelectedText("the plan"), nil), Mail: &m})
	actions := s.Actions(loaded(t, s)[0])
	runEnding(t, actionTitled(t, actions, shelllocale.T("launcher-action-send-by-mail")).Run(context.Background()))
	if got := f.noted(); !slices.Equal(got, []string{`compose [] "the plan" [] tok`}) {
		t.Errorf("calls %q, want the text as the message's body", got)
	}
	off := NewSelection(SelectionDeps{Read: selecting(SelectedText("the plan"), nil)})
	if slices.ContainsFunc(off.Actions(loaded(t, off)[0]), func(a Action) bool { return a.Title == shelllocale.T("launcher-action-send-by-mail") }) {
		t.Error("selected text offers Send by Mail without mail")
	}
}

func TestSelectedTextTranslatesDefinesAndRunsTheScriptsTakingIt(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "shout")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n# @lys.title Shout\n# @lys.argument text selection\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "plain")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n# @lys.title Plain\n# @lys.argument text\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var spawned [][]string
	env := Env{Spawn: func(argv []string) { spawned = append(spawned, argv) }}
	books := func(context.Context) []DefinitionBook { return nil }
	tr := &fakeTranslator{}
	t.Setenv("LANGUAGE", "de")
	s := NewSelection(SelectionDeps{
		Read: selecting(SelectedText("serendipity"), nil), Env: env, Translator: tr, Definitions: books,
		Scripts: NewScripts(ScriptsDeps{Env: env, Dir: dir}),
	})
	actions := s.Actions(loaded(t, s)[0])
	titles := actionTitles(actions)
	for _, want := range []string{shelllocale.T("launcher-selection-define"), "Shout"} {
		if !slices.Contains(titles, want) {
			t.Errorf("actions %q lack %q", titles, want)
		}
	}
	if slices.Contains(titles, "Plain") {
		t.Errorf("a script not taking the selection is offered: %q", titles)
	}
	closes(t, actionTitled(t, actions, "Shout").Run(context.Background()))
	if len(spawned) != 1 || !slices.Equal(spawned[0], []string{script, "serendipity"}) {
		t.Errorf("spawned %q", spawned)
	}
	define, ok := actionTitled(t, actions, shelllocale.T("launcher-selection-define")).Run(context.Background()).(Push)
	if !ok || define.Level.Message != shelllocale.T("launcher-define-none", i18n.Str("word", "serendipity")) {
		t.Errorf("Define with no dictionary gave %#v", define)
	}
}

func TestASelectedLinkAddressOrPathLeadsItsRows(t *testing.T) {
	file := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for text, first := range map[string]any{
		"https://example.org/a/b": selLink{}, "ada@example.org": selAddress{}, file: selPath{},
	} {
		s := NewSelection(SelectionDeps{Read: selecting(SelectedText(text), nil)})
		rows := loaded(t, s)
		if len(rows) != 2 || rows[1].ID != "selection-text" {
			t.Errorf("%q: rows %+v", text, rows)
			continue
		}
		if got, want := fmt.Sprintf("%T", rows[0].Data), fmt.Sprintf("%T", first); got != want {
			t.Errorf("%q: first row is %s, want %s", text, got, want)
		}
	}
	s := NewSelection(SelectionDeps{Read: selecting(SelectedText("https://example.org/a/b"), nil)})
	md := actionTitled(t, s.Actions(loaded(t, s)[0]), shelllocale.T("launcher-selection-copy-markdown"))
	if o, ok := md.Run(context.Background()).(Copy); !ok || o.Text != "[example.org/a/b](https://example.org/a/b)" {
		t.Errorf("Copy as Markdown gave %#v", o)
	}
}

func TestSelectedFilesAreMovedCopiedTrashedAndCompressed(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dest := t.TempDir()
	ops := &fakeFileOps{}
	s := NewSelection(SelectionDeps{Read: selecting(SelectedFiles{a, b}, nil), Files: FileSet{Home: dir, Ops: ops}})
	rows := loaded(t, s)
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-selection-files", i18n.Int("count", 2)) || rows[0].Preview.Path != a {
		t.Fatalf("rows %+v", rows)
	}
	actions := s.Actions(rows[0])
	push, ok := actionTitled(t, actions, shelllocale.T("launcher-files-move-to")).Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Move To… asks for no folder")
	}
	if o, ok := push.Level.Submit(context.Background(), filepath.Join(dest, "nowhere")).(Stay); !ok || o.Message == "" {
		t.Errorf("a folder that is not there gave %#v", o)
	}
	closes(t, push.Level.Submit(context.Background(), dest))
	closes(t, actionTitled(t, actions, shelllocale.T("launcher-files-trash")).Run(context.Background()))
	closes(t, actionTitled(t, actions, shelllocale.T("launcher-files-compress")).Run(context.Background()))
	want := []string{"move " + a + "," + b + " " + dest, "trash " + a + "," + b, "compress " + a + "," + b}
	if !slices.Equal(ops.did, want) {
		t.Errorf("did %q, want %q", ops.did, want)
	}
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	if f, ok := actionTitled(t, actions, shelllocale.T("launcher-files-trash")).Run(context.Background()).(Failed); !ok || !strings.Contains(f.Summary, b) {
		t.Errorf("a file gone by then gave %#v", f)
	}
	if len(ops.did) != len(want) {
		t.Errorf("a file gone was acted on: %q", ops.did)
	}
}

func TestNothingSelectedOrUnreadableShowsNoRows(t *testing.T) {
	for _, read := range []PrimarySelection{
		selecting(nil, ErrNoSelection), selecting(nil, errors.New("no data-control")), selecting(SelectedText("   "), nil),
		selecting(SelectedText(strings.Repeat("a", selectionMaxBytes+1)), nil),
	} {
		if rows := loaded(t, NewSelection(SelectionDeps{Read: read})); len(rows) != 0 {
			t.Errorf("rows %+v", rows)
		}
	}
}

func TestTheSelectionLevelSaysWhenItsSourceIsOff(t *testing.T) {
	read := selecting(SelectedText("x"), nil)
	off := NewSelectionRoot(config.LauncherSearchConfig{Providers: []config.LauncherSearchProvider{config.SearchApps}}, Deps{Selection: read}, t.TempDir())
	if off.Message != shelllocale.T("launcher-selection-off") || len(off.Providers) != 0 {
		t.Errorf("off: %+v", off)
	}
	on := NewSelectionRoot(config.LauncherSearchConfig{Providers: []config.LauncherSearchProvider{config.SearchSelection}}, Deps{Selection: read, Getenv: func(string) string { return "" }}, t.TempDir())
	if on.Message != "" || len(on.Providers) != 1 {
		t.Errorf("on: %+v", on)
	}
	sel := on.Providers[0].(*Selection)
	if sel.d.Web != nil || sel.d.Translator != nil || sel.d.Notes != nil {
		t.Errorf("sources left out still act: %+v", sel.d)
	}
}
