package search

import (
	"context"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/waittest"
)

// markingProvider is a fakeProvider whose rows but "Folder file" can be
// marked, its marked action naming the entries it was given.
type markingProvider struct {
	fakeProvider
	marked chan []string
}

func (*markingProvider) Markable(e Entry) bool { return e.ID != "Folder file" }

func (p *markingProvider) MarkedActions(marked []Entry) []Action {
	ids := make([]string, len(marked))
	for i, e := range marked {
		ids[i] = e.ID
	}
	return []Action{{Title: "Send", Run: func(context.Context) Outcome {
		p.marked <- ids
		return Close{}
	}}}
}

func rowTitled(t *testing.T, f Frame, title string) Row {
	t.Helper()
	for _, r := range f.Rows {
		if r.Entry != nil && r.Entry.Title == title {
			return r
		}
	}
	t.Fatalf("no row %q in %q", title, titles(f))
	return Row{}
}

func TestMarkedRowsShareOneActionsPanelInTheOrderTheyWereMarked(t *testing.T) {
	s := &sink{}
	p := &markingProvider{spec: Spec{Section: SectionNone}, entries: []Entry{entry("Alpha file"), entry("Beta file"), entry("Folder file")}, marked: make(chan []string, 1)}
	plain := &fakeProvider{spec: Spec{Section: SectionNone}, entries: []Entry{entry("Other file")}}
	e := start(t, s, nil, p, plain)
	e.SetQuery("file", 1)
	waittest.Until(t, func() bool { return len(titles(s.last())) == 4 }, "the rows")
	f := s.last()
	beta, ok := rowTitled(t, f, "Beta file").Mark()
	alpha, ok2 := rowTitled(t, f, "Alpha file").Mark()
	if !ok || !ok2 {
		t.Fatal("a markable row cannot be marked")
	}
	if _, ok := rowTitled(t, f, "Folder file").Mark(); ok {
		t.Error("a row its provider does not take was marked")
	}
	if _, ok := rowTitled(t, f, "Other file").Mark(); ok {
		t.Error("a row of a provider that marks nothing was marked")
	}
	if !rowTitled(t, f, "Beta file").Marks(beta) || rowTitled(t, f, "Alpha file").Marks(beta) {
		t.Error("a mark names another row than its own")
	}
	e.ShowMarkedActions([]Mark{beta, alpha})
	until(t, s, "Send")
	if got, want := s.last().Title, shelllocale.T("launcher-marked-title", i18n.Int("count", 2)); got != want || s.last().Depth != 1 {
		t.Errorf("the marked actions panel is %q at depth %d, want %q at 1", got, s.last().Depth, want)
	}
	e.Activate("0", 0)
	if got := waittest.For(t, p.marked, "the marked action"); !slices.Equal(got, []string{"Beta file", "Alpha file"}) {
		t.Errorf("the action got %q, want the marks in the order they were made", got)
	}
}

func TestMarkedFilesAreSentByMailTogether(t *testing.T) {
	f := newFakeMail(t)
	files := NewFiles(Env{}, FilesConfig{Send: NewSendByMail(mailOf(f, new([]string)))})
	plan, notes, dir := Entry{Data: &fileData{path: "/home/x/plan.txt"}}, Entry{Data: &fileData{path: "/home/x/notes.md"}}, Entry{Data: &fileData{path: "/home/x", dir: true}}
	if !files.Markable(plan) || files.Markable(dir) {
		t.Fatal("a file cannot be marked, or a folder can")
	}
	if NewFiles(Env{}, FilesConfig{}).Markable(plan) {
		t.Fatal("a file can be marked without mail to send it by")
	}
	runEnding(t, actionTitled(t, files.MarkedActions([]Entry{notes, plan}), shelllocale.T("launcher-action-send-by-mail")).Run(context.Background()))
	if got := f.noted(); !slices.Equal(got, []string{`compose [] ["/home/x/notes.md" "/home/x/plan.txt"] tok`}) {
		t.Fatalf("calls %q", got)
	}
}
