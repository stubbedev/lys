package search

import (
	"context"
	"io"
	"log"
	"maps"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// SnippetsDeps is what the snippets are filled with as they are used:
// the clipboard's newest text (nil fills no {clipboard}), the clock, and
// where a {uuid}'s bits are drawn from (nil fills none).
type SnippetsDeps struct {
	Snippets  []config.LauncherSnippet
	Previews  bool
	Clipboard ClipboardText
	Now       func() time.Time
	Random    io.Reader
}

// Snippets offers the configured snippets, found by name, keyword and
// folder: Paste enters one in the window the panel leaves focused, Copy
// puts it on the clipboard, each with its placeholders filled as it is
// used and its arguments asked for in turn first.
type Snippets struct {
	d    SnippetsDeps
	read []readSnippet
}

// readSnippet is a configured snippet and its text read for
// placeholders; err is why its text cannot be filled.
type readSnippet struct {
	config.LauncherSnippet
	template snippetTemplate
	err      error
}

// NewSnippets reads each snippet's placeholders once: one written wrongly
// is logged, and says why whenever it is used.
func NewSnippets(d SnippetsDeps) *Snippets {
	read := make([]readSnippet, len(d.Snippets))
	for i, s := range d.Snippets {
		t, err := parseSnippet(s.Text)
		if err != nil {
			log.Printf("launcher: snippet %q: %v", s.Name, err)
		}
		read[i] = readSnippet{LauncherSnippet: s, template: t, err: err}
	}
	return &Snippets{d: d, read: read}
}

// Spec implements Provider.
func (*Snippets) Spec() Spec { return Spec{Section: SectionLinks, Weight: 8} }

// Immediate implements Immediate: the snippets are the configuration's.
func (*Snippets) Immediate() {}

var iconSnippet launcher.Icon = launcher.IconName(symbolic.FileText)

// Load implements Loader: a row per snippet, its folder beside its first
// line.
func (s *Snippets) Load(_ context.Context, publish func([]Entry)) {
	entries := make([]Entry, 0, len(s.read))
	for i := range s.read {
		sn := &s.read[i]
		id := "snippet:" + sn.Name
		first, _, _ := strings.Cut(sn.Text, "\n")
		keywords := strings.TrimSpace(sn.Keyword + " " + sn.Folder)
		e := Entry{ID: id, Learn: id, Title: sn.Name, Subtitle: i18n.Detail(sn.Folder, first), Keywords: keywords, Icon: iconSnippet, LargeType: largeType(sn.Text), Data: sn}
		if s.d.Previews {
			e.Preview = launcher.Preview{Text: sn.Text}
		}
		entries = append(entries, e)
	}
	publish(entries)
}

// Actions implements Provider: Paste, then Copy.
func (s *Snippets) Actions(e Entry) []Action {
	sn, ok := e.Data.(*readSnippet)
	if !ok {
		return nil
	}
	return []Action{
		{Title: shelllocale.T("launcher-action-paste"), Icon: symbolic.Clipboard, Run: func(context.Context) Outcome {
			return s.use(sn, shelllocale.T("launcher-action-paste"), func(t Type) Outcome { return t })
		}},
		{Title: shelllocale.T("launcher-action-copy"), Icon: symbolic.Copy, Run: func(context.Context) Outcome {
			return s.use(sn, shelllocale.T("launcher-action-copy"), func(t Type) Outcome { return Copy{Text: t.Text} })
		}},
	}
}

// use fills sn, asking for its arguments first, and ends with what done
// makes of the filled text; a snippet that cannot be filled says why.
func (s *Snippets) use(sn *readSnippet, title string, done func(Type) Outcome) Outcome {
	if sn.err != nil {
		return s.failed(sn, sn.err)
	}
	if len(sn.template.args) == 0 {
		return s.fill(sn, nil, done)
	}
	return Push{Level: s.argumentLevel(sn, title, map[string]string{}, done)}
}

// argumentLevel asks for the first of sn's arguments values lacks: Enter
// takes it and asks for the next, or, after the last, fills sn.
func (s *Snippets) argumentLevel(sn *readSnippet, title string, values map[string]string, done func(Type) Outcome) *Level {
	name := sn.template.args[len(values)]
	last := len(values) == len(sn.template.args)-1
	submitTitle := shelllocale.T("launcher-snippet-next")
	if last {
		submitTitle = title
	}
	return &Level{
		Title: sn.Name, Placeholder: name, SubmitTitle: submitTitle,
		Submit: func(_ context.Context, text string) Outcome {
			given := maps.Clone(values)
			given[name] = text
			if last {
				return s.fill(sn, given, done)
			}
			return Replace{Level: s.argumentLevel(sn, title, given, done)}
		},
	}
}

// fill is sn filled now with the arguments args, ended by done.
func (s *Snippets) fill(sn *readSnippet, args map[string]string, done func(Type) Outcome) Outcome {
	t, err := sn.template.fill(&snippetFill{now: s.d.Now(), clipboard: s.d.Clipboard, random: s.d.Random, args: args})
	if err != nil {
		return s.failed(sn, err)
	}
	return done(t)
}

// failed says why sn cannot be used.
func (*Snippets) failed(sn *readSnippet, err error) Outcome {
	return Failed{Summary: shelllocale.T("launcher-snippet-unusable", i18n.Str("name", sn.Name)), Err: err}
}
