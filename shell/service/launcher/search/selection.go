package search

import (
	"context"
	"errors"
	"log"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/service/translate"
)

// Selected is what the primary selection holds that the panel acts on:
// SelectedText or SelectedFiles.
type Selected interface{ isSelected() }

// SelectedText is selected text.
type SelectedText string

// SelectedFiles are the absolute paths of the files a selection names
// (text/uri-list), at least one.
type SelectedFiles []string

func (SelectedText) isSelected()  {}
func (SelectedFiles) isSelected() {}

// ErrNoSelection is a primary selection holding neither text nor files.
var ErrNoSelection = errors.New("the primary selection holds no text and no files")

// PrimarySelection reads the primary selection, ErrNoSelection when it
// holds nothing to act on.
type PrimarySelection func(ctx context.Context) (Selected, error)

// selectionMaxBytes bounds the selected text acted on: past it, a row of
// it says nothing a person reads.
const selectionMaxBytes = 64 << 10

// SelectionDeps are what the selection's rows read and act through.
// Each one nil, or Web empty, leaves its actions out.
type SelectionDeps struct {
	Read        PrimarySelection
	Env         Env
	Home        string
	Web         *Web
	Translator  Translator
	Definitions DefinitionBooks
	Notes       NoteStore
	Mail        *Mail
	Files       FileSet
	// Scripts are the script commands, those taking the selection
	// offered for text.
	Scripts *Scripts
}

// Selection offers what can be done with the primary selection, as
// `lysctl launcher -show selection` opens on it: for text, search the
// web, copy it transformed, translate, define, save as a note, the
// script commands taking it, and Large Type; for a link, open it, open
// it with another app or copy it as Markdown; for an address, write to
// it; for a path, open or reveal it; for files, what the file buffer
// does with them. The selection is read once, as the level opens.
type Selection struct{ d SelectionDeps }

// NewSelection reads and acts through d.
func NewSelection(d SelectionDeps) *Selection { return &Selection{d: d} }

// Spec implements Provider.
func (*Selection) Spec() Spec { return Spec{Section: SectionNone} }

// The rows' data: the selected text, and the scripts taking it; a link,
// an address or a path found in it; the selected files.
type (
	selText struct {
		text    string
		scripts []Script
	}
	selLink    struct{ link string }
	selAddress struct{ addr string }
	selPath    struct{ path string }
	selFiles   struct{ paths []string }
)

// Load implements Loader: the rows of what is selected; none for an
// empty selection, or one that cannot be read, which is logged.
func (s *Selection) Load(ctx context.Context, publish func([]Entry)) {
	sel, err := s.d.Read(ctx)
	if err != nil {
		if !errors.Is(err, ErrNoSelection) && ctx.Err() == nil {
			log.Printf("launcher: the primary selection: %v", err)
		}
		return
	}
	switch v := sel.(type) {
	case SelectedText:
		publish(s.textRows(string(v)))
	case SelectedFiles:
		publish([]Entry{filesRow(v)})
	}
}

// textRows are a link's, an address's or a path's row, when text is
// one, then the text's.
func (s *Selection) textRows(text string) []Entry {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > selectionMaxBytes {
		return nil
	}
	var rows []Entry
	if !strings.ContainsAny(text, "\n\r") {
		if link, ok := matchLink(nil, text); ok {
			rows = append(rows, Entry{ID: "selection-link", Title: shelllocale.T("launcher-clip-open-link"), Subtitle: link, Icon: launcher.IconName(symbolic.Open), Data: selLink{link: link}})
		}
		if addr, ok := matchAddress(nil, text); ok {
			rows = append(rows, Entry{ID: "selection-address", Title: shelllocale.T("launcher-clip-write-to", i18n.Str("address", addr)), Icon: launcher.IconName(symbolic.Send), Data: selAddress{addr: addr}})
		}
		if path, ok := matchPath(s.d.Home, text); ok {
			rows = append(rows, Entry{ID: "selection-path", Title: shelllocale.T("launcher-clip-open-path", i18n.Str("name", filepath.Base(path))), Subtitle: path, Icon: launcher.IconName(symbolic.FolderOpen), Preview: launcher.Preview{Path: path}, Data: selPath{path: path}})
		}
	}
	first, _, _ := strings.Cut(text, "\n")
	return append(rows, Entry{
		ID: "selection-text", Title: first, Subtitle: shelllocale.T("launcher-selection-text"), Icon: iconTransform,
		Preview: launcher.Preview{Text: text}, LargeType: largeType(text), Data: selText{text: text, scripts: s.selectionScripts()},
	})
}

// selectionScripts are the script commands whose first argument takes
// the selection.
func (s *Selection) selectionScripts() []Script {
	if s.d.Scripts == nil {
		return nil
	}
	return listScripts(s.d.Scripts.d.Dir, func(sc Script) bool {
		return sc.Mode == ScriptCommand && len(sc.Args) > 0 && sc.Args[0].Kind == ArgSelection
	})
}

// filesRow is the selected files' row, one file previewed for Quick
// Look.
func filesRow(paths SelectedFiles) Entry {
	title := filepath.Base(paths[0])
	if len(paths) > 1 {
		title = shelllocale.T("launcher-selection-files", i18n.Int("count", int64(len(paths))))
	}
	return Entry{
		ID: "selection-files", Title: title, Subtitle: filepath.Dir(paths[0]), Icon: iconFolder,
		Preview: launcher.Preview{Path: paths[0]}, Data: selFiles{paths: slices.Clone(paths)},
	}
}

// Actions implements Provider.
func (s *Selection) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case selText:
		return s.textActions(d)
	case selLink:
		return s.linkActions(d.link)
	case selAddress:
		return []Action{writeToAction(s.d.Env, s.d.Mail, d.addr)}
	case selPath:
		return pathActions(s.d.Env, d.path)
	case selFiles:
		actions := s.d.Files.Actions(d.paths)
		if len(d.paths) == 1 {
			actions = append(actions, s.d.Env.revealAction(d.paths[0])...)
		}
		return actions
	}
	return nil
}

func (s *Selection) textActions(d selText) []Action {
	var out []Action
	if s.d.Web != nil {
		if title, target, ok := s.d.Web.search(d.text); ok {
			out = append(out, Action{Title: title, Icon: symbolic.Globe, Run: func(context.Context) Outcome {
				return s.d.Env.open(title, target)
			}})
		}
	}
	out = append(out, Action{Title: shelllocale.T("launcher-selection-transform"), Icon: symbolic.Type, Run: func(context.Context) Outcome {
		return Push{Level: textLevel(shelllocale.T("launcher-selection-transform"), transformRows(d.text))}
	}})
	if target, ok := translate.ParseLanguage(SessionLanguage()); ok && s.d.Translator != nil {
		out = append(out, translateAction(s.d.Translator, d.text, target))
	}
	if word := d.text; s.d.Definitions != nil && !strings.ContainsAny(word, " \t\n") {
		out = append(out, Action{Title: shelllocale.T("launcher-selection-define"), Icon: symbolic.ScanText, Run: func(ctx context.Context) Outcome {
			return Push{Level: definitionsLevel(s.d.Definitions(ctx), word)}
		}})
	}
	if s.d.Notes != nil {
		out = append(out, Action{Title: shelllocale.T("launcher-note-save"), Icon: symbolic.FileText, Run: func(ctx context.Context) Outcome {
			return saveNote(ctx, s.d.Notes, s.d.Env.Undo, d.text)
		}})
	}
	if s.d.Mail != nil {
		out = append(out, composeAction(*s.d.Mail, shelllocale.T("launcher-action-send-by-mail"), mail.NewMessage{Body: d.text}))
	}
	for _, sc := range d.scripts {
		out = append(out, Action{Title: sc.Title, Icon: symbolic.Terminal, Run: func(ctx context.Context) Outcome {
			return s.d.Scripts.withValues(ctx, sc, []string{d.text})
		}})
	}
	return append(out, copyAction(shelllocale.T("launcher-action-copy"), d.text))
}

// transformRows are text through each transform that applies to it.
func transformRows(text string) []Entry {
	var rows []Entry
	for _, t := range transforms {
		out, ok := t.apply(text)
		if !ok || out == text {
			continue
		}
		rows = append(rows, textAnswer("transform:"+t.word, shelllocale.T(t.key), iconTransform, out))
	}
	return rows
}

func (s *Selection) linkActions(link string) []Action {
	out := []Action{{Title: shelllocale.T("launcher-clip-open-link"), Icon: symbolic.Open, Run: func(context.Context) Outcome {
		return s.d.Env.open(shelllocale.T("launcher-clip-open-link"), link)
	}}}
	if apps := s.d.Env.URLAppsBesides; apps != nil {
		title := shelllocale.T("launcher-action-open-with")
		out = append(out, Action{Title: title, Icon: symbolic.AppWindow, Run: func(context.Context) Outcome {
			list, err := apps(link, "")
			if err != nil {
				return failed(title, err)
			}
			return appsLevel(title, link, list, func() Outcome { return nil })
		}})
	}
	return append(out, copyAction(shelllocale.T("launcher-selection-copy-markdown"), markdownLink(linkName(link), link)))
}

// linkName is how a link with no title is named in Markdown: its host
// and path.
func linkName(link string) string {
	if u, err := url.Parse(link); err == nil && u.Host != "" {
		return strings.TrimSuffix(u.Host+u.EscapedPath(), "/")
	}
	return link
}

// SelectionLevel is the level `lysctl launcher -show selection` opens
// on: the selection's rows, or, with the selection source left out of
// launcher.search.providers, a message saying so.
func SelectionLevel(s *Selection) *Level {
	level := &Level{Title: shelllocale.T("launcher-selection-title"), Placeholder: shelllocale.T("launcher-placeholder-filter")}
	if s == nil {
		level.Message = shelllocale.T("launcher-selection-off")
		return level
	}
	level.Providers = []Provider{s}
	return level
}
