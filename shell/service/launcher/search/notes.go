package search

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/undoing"
)

// NoteStore keeps the notes (notesapi.Client): a note no longer there is
// notesapi.ErrNoSuchNote.
type NoteStore interface {
	List(ctx context.Context, v notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, error)
	Read(ctx context.Context, id notesapi.ID) ([]byte, error)
	Create(ctx context.Context, folder string, text []byte) (notesapi.Created, error)
	Delete(ctx context.Context, ids []notesapi.ID) (notesapi.Token, error)
	Undo(ctx context.Context, t notesapi.Token) (notesapi.Token, error)
}

// NoteWindows opens a note in a floating window of its own, or brings
// the window it is open in to the front (those of lys-notes-client): Show
// returns once it has, notesapi.ErrNoSuchNote for a note no longer there.
type NoteWindows interface {
	Show(ctx context.Context, id notesapi.ID) error
}

// NoteWall is the note on the wallpaper.
type NoteWall interface {
	// Shown is the note that is there, "" for none.
	Shown() notesapi.ID
	Put(ctx context.Context, id notesapi.ID) error
	TakeOff(ctx context.Context) error
}

// noteWord starts a note: `note call the bank`.
const noteWord = "note "

var errEmptyNote = errors.New("an empty note is not saved")

var iconNote launcher.Icon = launcher.IconName(symbolic.FileText)

// NoteAnswer answers `note …` with saving it. Any other query costs one
// comparison.
type NoteAnswer struct {
	store NoteStore
	undo  undoing.Offer
}

// NewNoteAnswer saves notes in store.
func NewNoteAnswer(store NoteStore, undo undoing.Offer) *NoteAnswer {
	return &NoteAnswer{store: store, undo: undo}
}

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
	return []Action{{Title: e.Title, Icon: symbolic.FileText, Run: func(ctx context.Context) Outcome {
		return saveNote(ctx, a.store, a.undo, n.text)
	}}}
}

// saveNote saves text as a new note, which undo offers to take back, and closes
// the panel.
func saveNote(ctx context.Context, store NoteStore, undo undoing.Offer, text string) Outcome {
	text = strings.TrimSpace(text)
	if text == "" {
		return failed(shelllocale.T("launcher-note-save"), errEmptyNote)
	}
	created, err := store.Create(ctx, "", []byte(text+"\n"))
	if err != nil {
		return failed(shelllocale.T("launcher-note-save"), err)
	}
	undo(shelllocale.T("undo-note-saved"), undoing.By(created.Undo, store.Undo))
	return Close{}
}

// Notes lists the notes from two typed letters, found by how they begin and
// laid out in the preview, with New Note to write one: Open Note Window
// where the shell has note windows, Open, Copy Text, Copy Link, Show on Wallpaper
// and Delete. It reads
// the notes once as the panel opens.
type Notes struct {
	store   NoteStore
	env     Env
	windows NoteWindows
	wall    NoteWall
}

// NewNotes lists store's notes, opened through env, and in windows of
// their own through windows (nil offers none), and puts them on wall (nil
// offers it not).
func NewNotes(store NoteStore, env Env, windows NoteWindows, wall NoteWall) *Notes {
	return &Notes{store: store, env: env, windows: windows, wall: wall}
}

// Spec implements Provider.
func (*Notes) Spec() Spec { return Spec{Section: SectionNotes, MinQuery: 2} }

// noteCommand is the data of a row that begins something with a note.
type noteCommand struct {
	title string
	level func() *Level
}

// all are the notes, the last changed first.
func (n *Notes) all(ctx context.Context) ([]notesapi.Entry, error) {
	var all []notesapi.Entry
	for after := (notesapi.Place{}); ; after = all[len(all)-1].Place() {
		page, err := n.store.List(ctx, notesapi.View{Kind: notesapi.All}, after, notesapi.MaxEntries)
		all = append(all, page...)
		if err != nil || len(page) < notesapi.MaxEntries {
			return all, err
		}
	}
}

// commands are the rows that begin something: New Note, and Show a Note on the
// Wallpaper.
func (n *Notes) commands() []Entry {
	rows := []Entry{{
		ID: "note-new", Learn: "note-new", Title: shelllocale.T("launcher-note-new"), Keywords: shelllocale.T("launcher-note-keywords"),
		Icon: iconNote, Data: noteCommand{title: shelllocale.T("launcher-note-new"), level: n.newNoteLevel},
	}}
	if n.wall == nil {
		return rows
	}
	title := shelllocale.T("launcher-note-wallpaper")
	return append(rows, Entry{
		ID: rowid.NoteOnWallpaper, Learn: rowid.NoteOnWallpaper, Title: title, Icon: launcher.IconName(symbolic.Image), Data: noteCommand{title: title, level: n.wallLevel},
	})
}

// wallLevel lists the notes, to put one on the wallpaper.
func (n *Notes) wallLevel() *Level {
	return &Level{Title: shelllocale.T("launcher-note-wallpaper"), Placeholder: shelllocale.T("launcher-note-wallpaper-placeholder"), Providers: []Provider{wallNotes{n}}}
}

// wallNotes are the notes to choose the one on the wallpaper from.
type wallNotes struct{ notes *Notes }

// Spec implements Provider.
func (wallNotes) Spec() Spec { return Spec{Section: SectionNotes} }

// Load implements Loader.
func (w wallNotes) Load(ctx context.Context, publish func([]Entry)) {
	publish(w.notes.rows(ctx))
}

// Actions implements Provider: Show on Wallpaper.
func (w wallNotes) Actions(e Entry) []Action {
	note, ok := e.Data.(notesapi.Entry)
	if !ok {
		return nil
	}
	return []Action{w.notes.putOnWall(note)}
}

func (n *Notes) putOnWall(note notesapi.Entry) Action {
	title := shelllocale.T("launcher-action-note-on-wallpaper")
	return n.held(note, Action{Title: title, Icon: symbolic.Image, Run: func(ctx context.Context) Outcome {
		if err := n.wall.Put(ctx, note.ID); err != nil {
			return failed(title, err)
		}
		return Close{}
	}})
}

// wallAction puts note on the wallpaper, or takes it off.
func (n *Notes) wallAction(note notesapi.Entry) Action {
	if n.wall.Shown() != note.ID {
		return n.putOnWall(note)
	}
	title := shelllocale.T("launcher-action-note-off-wallpaper")
	return Action{Title: title, Icon: symbolic.Image, Run: func(ctx context.Context) Outcome {
		if err := n.wall.TakeOff(ctx); err != nil {
			return failed(title, err)
		}
		return Close{}
	}}
}

// Load implements Loader: the commands, then each note.
func (n *Notes) Load(ctx context.Context, publish func([]Entry)) {
	publish(append(n.commands(), n.rows(ctx)...))
}

// rows are the notes; none when they cannot be read, which is logged.
func (n *Notes) rows(ctx context.Context) []Entry {
	list, err := n.all(ctx)
	if err != nil {
		logRead(ctx, "the notes", err)
		return nil
	}
	entries := make([]Entry, 0, len(list))
	shell := shelllocale.Desktop()
	for _, note := range list {
		id := "note:" + note.Path
		if note.Title == "" {
			note.Title = shelllocale.T("launcher-note-untitled")
		}
		entries = append(entries, Entry{
			ID: id, Learn: id, Title: note.Title, Subtitle: shell.DateTime(time.Unix(0, note.Modified)),
			Keywords: note.Excerpt + " " + strings.Join(note.Tags, " "),
			Icon:     iconNote, Preview: launcher.Preview{Path: note.Path}, LargeType: largeType(strings.TrimSpace(note.Title + "\n" + note.Excerpt)), Data: note,
		})
	}
	return entries
}

// Actions implements Provider.
func (n *Notes) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case noteCommand:
		return []Action{{Title: d.title, Icon: symbolic.FileText, Run: func(context.Context) Outcome { return Push{Level: d.level()} }}}
	case notesapi.Entry:
		return n.noteActions(d)
	}
	return nil
}

// newNoteLevel takes a note's text as typed: Enter saves it.
func (n *Notes) newNoteLevel() *Level {
	return &Level{
		Title: shelllocale.T("launcher-note-new"), Placeholder: shelllocale.T("launcher-note-placeholder"), SubmitTitle: shelllocale.T("launcher-note-save"),
		Submit: func(ctx context.Context, text string) Outcome { return saveNote(ctx, n.store, n.env.Undo, text) },
	}
}

// noteFailed is what a note's action failing with err says: that the
// note is no longer there, or what failed.
func noteFailed(note notesapi.Entry, err error) Outcome {
	if errors.Is(err, notesapi.ErrNoSuchNote) {
		return Failed{Summary: shelllocale.T("launcher-note-gone", i18n.Str("note", note.Title)), Err: err}
	}
	return failed(note.Title, err)
}

// held is a, run only while note is still there.
func (n *Notes) held(note notesapi.Entry, a Action) Action {
	run := a.Run
	a.Run = func(ctx context.Context) Outcome {
		if _, err := n.store.Read(ctx, note.ID); err != nil {
			return noteFailed(note, err)
		}
		return run(ctx)
	}
	return a
}

func (n *Notes) noteActions(note notesapi.Entry) []Action {
	actions := make([]Action, 0, 6)
	if n.windows != nil {
		actions = append(actions, Action{Title: shelllocale.T("launcher-action-open-note-window"), Icon: symbolic.AppWindow, Run: func(ctx context.Context) Outcome {
			if err := n.windows.Show(ctx, note.ID); err != nil {
				return noteFailed(note, err)
			}
			return Close{}
		}})
	}
	actions = append(actions,
		n.held(note, Action{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.FileText, Run: func(context.Context) Outcome {
			return n.env.open(note.Title, note.Path)
		}}),
		Action{Title: shelllocale.T("launcher-action-copy-text"), Icon: symbolic.Copy, Run: func(ctx context.Context) Outcome {
			text, err := n.store.Read(ctx, note.ID)
			if err != nil {
				return noteFailed(note, err)
			}
			return Copy{Text: string(text)}
		}},
		n.held(note, linkAction(link.Address{Kind: link.Note, ID: string(note.ID)})),
	)
	if n.wall != nil {
		actions = append(actions, n.wallAction(note))
	}
	return append(actions, Action{Title: shelllocale.T("launcher-action-delete-note"), Icon: symbolic.Delete, Key: ActionKeyDelete, Run: func(ctx context.Context) Outcome {
		deleted, err := n.store.Delete(ctx, []notesapi.ID{note.ID})
		if err != nil {
			return noteFailed(note, err)
		}
		n.env.Undo(shelllocale.T("undo-deleted", i18n.Str("what", note.Title)), undoing.By(deleted, n.store.Undo))
		return Reload{}
	}})
}
