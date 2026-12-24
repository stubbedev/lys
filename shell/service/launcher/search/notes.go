package search

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/notes"
)

// NoteStore keeps the Markdown notes (*notes.Store): a note no longer on
// disk is notes.ErrGone.
type NoteStore interface {
	List() ([]notes.Note, error)
	Read(path string) (notes.Note, error)
	Create(text string) (notes.Note, error)
	Delete(path string) error
}

// NoteWindows opens a note in a floating window of its own, or brings
// the window it is open in to the front (the shell's note windows): Show
// returns once it has, notes.ErrGone for a note no longer on disk.
type NoteWindows interface {
	Show(ctx context.Context, path string) error
}

// noteWord starts a note: `note call the bank`.
const noteWord = "note "

// noteKeywordsMax bounds how much of a note's text its row is searched
// by, so a long note costs each keystroke no more than a short one.
const noteKeywordsMax = 1024

var iconNote launcher.Icon = launcher.IconName(symbolic.FileText)

// NoteAnswer answers `note …` with saving it. Any other query costs one
// comparison.
type NoteAnswer struct {
	store NoteStore
}

// NewNoteAnswer saves notes in store.
func NewNoteAnswer(store NoteStore) *NoteAnswer { return &NoteAnswer{store: store} }

// Spec implements Provider.
func (*NoteAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*NoteAnswer) prefixes() []string { return []string{"note"} }

// newNote is an answer's data: the text to save.
type newNote struct{ text string }

// Answer implements Answerer.
func (*NoteAnswer) Answer(query string) []Entry {
	text, ok := typedArg(query, noteWord)
	if !ok || text == "" {
		return nil
	}
	return []Entry{{ID: "note-save", Title: shelllocale.T("launcher-note-save"), Subtitle: text, Icon: iconNote, Data: newNote{text: text}}}
}

// Actions implements Provider: Save Note.
func (a *NoteAnswer) Actions(e Entry) []Action {
	n, ok := e.Data.(newNote)
	if !ok {
		return nil
	}
	return []Action{{Title: e.Title, Icon: symbolic.FileText, Run: func(context.Context) Outcome {
		return saveNote(a.store, n.text)
	}}}
}

// saveNote saves text as a new note and closes the panel.
func saveNote(store NoteStore, text string) Outcome {
	if _, err := store.Create(text); err != nil {
		return failed(shelllocale.T("launcher-note-save"), err)
	}
	return Close{}
}

// Notes lists the notes from two typed letters, found by their text and
// laid out in the preview, with New Note to write one: Open Note Window
// where the shell has note windows, Open, Copy Text and Delete. It reads
// the notes once as the panel opens.
type Notes struct {
	store   NoteStore
	env     Env
	windows NoteWindows
}

// NewNotes lists store's notes, opened through env, and in windows of
// their own through windows (nil offers none).
func NewNotes(store NoteStore, env Env, windows NoteWindows) *Notes {
	return &Notes{store: store, env: env, windows: windows}
}

// Spec implements Provider.
func (*Notes) Spec() Spec { return Spec{Section: SectionNotes, MinQuery: 2} }

// noteCommand is the New Note row's data.
type noteCommand struct{}

// Load implements Loader: New Note, then each note; no notes when the
// directory cannot be read, which is logged.
func (n *Notes) Load(ctx context.Context, publish func([]Entry)) {
	newRow := Entry{
		ID: "note-new", Learn: "note-new", Title: shelllocale.T("launcher-note-new"), Keywords: shelllocale.T("launcher-note-keywords"),
		Icon: iconNote, Data: noteCommand{},
	}
	list, err := n.store.List()
	if err != nil {
		logRead(ctx, "the notes", err)
		publish([]Entry{newRow})
		return
	}
	entries := make([]Entry, 0, len(list)+1)
	entries = append(entries, newRow)
	shell := shelllocale.Desktop()
	for _, note := range list {
		keywords := note.Text
		if len(keywords) > noteKeywordsMax {
			keywords = keywords[:noteKeywordsMax]
		}
		id := "note:" + note.Path
		title := note.Title
		if title == "" {
			title = shelllocale.T("launcher-note-untitled")
		}
		entries = append(entries, Entry{
			ID: id, Learn: id, Title: title, Subtitle: shell.DateTime(note.Modified), Keywords: keywords,
			Icon: iconNote, Preview: launcher.Preview{Path: note.Path}, LargeType: largeType(note.Text), Data: note,
		})
	}
	publish(entries)
}

// Actions implements Provider.
func (n *Notes) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case noteCommand:
		return []Action{{Title: shelllocale.T("launcher-note-new"), Icon: symbolic.FileText, Run: func(context.Context) Outcome {
			return Push{Level: n.newNoteLevel()}
		}}}
	case notes.Note:
		return n.noteActions(d)
	}
	return nil
}

// newNoteLevel takes a note's text as typed: Enter saves it.
func (n *Notes) newNoteLevel() *Level {
	return &Level{
		Title: shelllocale.T("launcher-note-new"), Placeholder: shelllocale.T("launcher-note-placeholder"), SubmitTitle: shelllocale.T("launcher-note-save"),
		Submit: func(_ context.Context, text string) Outcome { return saveNote(n.store, text) },
	}
}

// noteFailed is what a note's action failing with err says: that the
// note is no longer there, or what failed.
func noteFailed(note notes.Note, err error) Outcome {
	if errors.Is(err, notes.ErrGone) {
		return Failed{Summary: shelllocale.T("launcher-note-gone", i18n.Str("note", note.Title)), Err: err}
	}
	return failed(note.Title, err)
}

func (n *Notes) noteActions(note notes.Note) []Action {
	actions := make([]Action, 0, 4)
	if n.windows != nil {
		actions = append(actions, Action{Title: shelllocale.T("launcher-action-open-note-window"), Icon: symbolic.AppWindow, Run: func(ctx context.Context) Outcome {
			if err := n.windows.Show(ctx, note.Path); err != nil {
				return noteFailed(note, err)
			}
			return Close{}
		}})
	}
	return append(actions,
		Action{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.FileText, Run: func(context.Context) Outcome {
			if _, err := n.store.Read(note.Path); err != nil {
				return noteFailed(note, err)
			}
			return n.env.open(note.Title, note.Path)
		}},
		Action{Title: shelllocale.T("launcher-action-copy-text"), Icon: symbolic.Copy, Run: func(context.Context) Outcome {
			current, err := n.store.Read(note.Path)
			if err != nil {
				return noteFailed(note, err)
			}
			return Copy{Text: current.Text}
		}},
		Action{Title: shelllocale.T("launcher-action-delete-note"), Icon: symbolic.Delete, Key: ActionKeyDelete, Run: func(context.Context) Outcome {
			if err := n.store.Delete(note.Path); err != nil {
				return noteFailed(note, err)
			}
			return Reload{}
		}},
	)
}
