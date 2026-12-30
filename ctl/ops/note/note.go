// Package note is the operations on the notes.
package note

import (
	"context"
	"errors"
	"iter"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/notes/notesapi"
)

// Noun is `lysctl note`.
func Noun(c *dial.Connections) op.Noun { return noun(onNotes1(c), onNotesClient1(c)) }

func noun(on op.Service[keeper], in op.Service[shown]) op.Noun {
	on = op.Within(on, func(k keeper, limits op.Limits) keeper { return limited{keeper: k, limits: limits} })
	in = op.Within(in, func(s shown, limits op.Limits) shown {
		return shown{keeper: limited{keeper: s.keeper, limits: limits}, window: s.window}
	})
	return op.Noun{
		Name:    "note",
		Area:    op.Apps,
		Summary: locale.Key("note-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), search(on), read(on), create(on), write(on), remove(on), pin(on, true), pin(on, false), move(on), versions(on), restore(on),
				folders(on), createFolder(on), renameFolder(on), deleteFolder(on),
				open(on, in), compose(in), watch(on),
			}
		},
	}
}

// Note is a note as a list has it.
type Note struct {
	// ID is the path of its file in the folder of the notes.
	ID       string    `json:"id"`
	Path     string    `json:"path"`
	Title    string    `json:"title"`
	Excerpt  string    `json:"excerpt,omitempty"`
	Tags     []string  `json:"tags"`
	Pinned   bool      `json:"pinned"`
	Modified time.Time `json:"modified"`
}

func (n Note) id() notesapi.ID { return notesapi.ID(n.ID) }

func (n Note) called(name string) bool { return strings.EqualFold(n.Title, name) || n.ID == name }

func (n Note) line() op.Document { return op.Answer(op.Text(n.Title), op.Text(n.ID).In(op.Muted)) }

func describe(e notesapi.Entry) Note {
	return Note{ID: string(e.ID), Path: e.Path, Title: e.Title, Excerpt: e.Excerpt, Tags: e.Tags, Pinned: e.Pinned, Modified: time.Unix(0, e.Modified)}
}

func describeAll(entries []notesapi.Entry, err error) ([]Note, error) {
	out := make([]Note, len(entries))
	for i, e := range entries {
		out[i] = describe(e)
	}
	return out, err
}

func fields() op.Fields[Note] {
	return op.Fields[Note]{
		{Label: "note-label-title", Value: func(n Note) op.Value { return op.Text(n.Title) }},
		{Label: "note-label-note", Value: func(n Note) op.Value { return op.Text(n.ID).In(op.Muted) }},
		{Label: "note-label-tags", Value: func(n Note) op.Value { return op.Text(strings.Join(n.Tags, " ")) }},
		{Label: "note-label-modified", Value: func(n Note) op.Value { return op.Time(n.Modified.Local()).In(op.Muted) }},
	}
}

func table(empty locale.Key) func([]Note) op.Document {
	return fields().Table(empty, func(n Note) bool { return n.Pinned })
}

// find is the note that goes by name, its ID or its title.
func find(ctx context.Context, k keeper, name string) (Note, error) {
	e, err := k.Entry(ctx, notesapi.ID(name))
	if err == nil {
		return describe(e), nil
	}
	if !errors.Is(err, notesapi.ErrNoSuchNote) {
		return Note{}, err
	}
	about, err := describeAll(k.Search(ctx, name, notesapi.MaxEntries))
	if err != nil {
		return Note{}, err
	}
	return named.One(named.Kind{NoneCalled: "note-error-none-called", SeveralCalled: "note-error-several-called"}, about, name, Note.called)
}

func noteParam(on op.Service[keeper], name *string) op.Param {
	return op.Arg("note", name, locale.Key("note-param-note")).Completing(named.Completing(on, func(ctx context.Context, k keeper) ([]notesapi.Entry, error) {
		return k.List(ctx, notesapi.View{Kind: notesapi.All}, notesapi.Place{}, notesapi.MaxEntries)
	}, func(e notesapi.Entry) op.Candidate {
		return op.Candidate{Value: string(e.ID), Help: locale.Verbatim(e.Title)}
	}))
}

type listParams struct {
	Folder string
	Tag    string
	Pinned bool
}

func (p listParams) view() (notesapi.View, error) {
	v := notesapi.View{Kind: notesapi.All}
	given := 0
	for _, only := range []struct {
		kind  notesapi.Kind
		name  string
		given bool
	}{{notesapi.Within, p.Folder, p.Folder != ""}, {notesapi.Tagged, p.Tag, p.Tag != ""}, {notesapi.Pinned, "", p.Pinned}} {
		if only.given {
			given++
			v.Kind, v.Name = only.kind, only.name
		}
	}
	if given > 1 {
		return v, op.Fail(op.Misused, "note-error-one-view")
	}
	return v, nil
}

func list(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, listParams, []Note]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("note-list"),
		Params: func(p *listParams) []op.Param {
			return []op.Param{
				op.Flag("folder", &p.Folder, locale.Key("note-list-folder")),
				op.Flag("tag", &p.Tag, locale.Key("note-list-tag")),
				op.Flag("pinned", &p.Pinned, locale.Key("note-list-pinned")),
			}
		},
		Run: func(ctx context.Context, k keeper, p listParams) ([]Note, error) {
			v, err := p.view()
			if err != nil {
				return nil, err
			}
			return describeAll(k.List(ctx, v, notesapi.Place{}, notesapi.MaxEntries))
		},
		View: table("note-empty"),
	})
}

// most is how many notes are found at most.
const most = 100

func search(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, []string, []Note]{
		Verb: "search", Effect: op.Read,
		Summary: locale.Key("note-search"),
		Params: func(words *[]string) []op.Param {
			return []op.Param{op.Arg("words", words, locale.Key("note-search-words"))}
		},
		Run: func(ctx context.Context, k keeper, words []string) ([]Note, error) {
			return describeAll(k.Search(ctx, strings.Join(words, " "), most))
		},
		View: table("note-search-empty"),
	})
}

// Text is what a note holds.
type Text struct {
	ID string `json:"id"`
	op.Content
}

type versionParams struct {
	Note    string
	Version int64
}

func read(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, versionParams, Text]{
		Verb: "read", Effect: op.Read,
		Summary: locale.Key("note-read"),
		Params: func(p *versionParams) []op.Param {
			return []op.Param{noteParam(on, &p.Note), op.Flag("version", &p.Version, locale.Key("note-read-version"))}
		},
		Run: func(ctx context.Context, k keeper, p versionParams) (Text, error) {
			n, err := find(ctx, k, p.Note)
			if err != nil {
				return Text{}, err
			}
			var text []byte
			if p.Version != 0 {
				text, err = k.VersionText(ctx, n.id(), p.Version)
			} else {
				text, err = k.Read(ctx, n.id())
			}
			return Text{ID: n.ID, Content: op.ContentOf(text)}, err
		},
		View: func(t Text) op.Document { return t.Raw() },
	})
}

type createParams struct {
	Text   string
	Folder string
}

func create(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, createParams, Note]{
		Verb: "create", Effect: op.Write,
		Summary:  locale.Key("note-create"),
		Examples: []op.Example{{Args: "'# Groceries' --folder home", Does: locale.Key("note-create-example")}},
		Params: func(p *createParams) []op.Param {
			return []op.Param{
				op.Arg("text", &p.Text, locale.Key("note-param-text")).OrStdin(),
				op.Flag("folder", &p.Folder, locale.Key("note-create-into")),
			}
		},
		Run: func(ctx context.Context, k keeper, p createParams) (Note, error) {
			added, err := k.Create(ctx, p.Folder, []byte(p.Text))
			if err != nil {
				return Note{}, err
			}
			e, err := k.Entry(ctx, added.ID)
			return describe(e), err
		},
		View: Note.line,
	})
}

type writeParams struct{ Note, Text string }

// put makes text what a note holds.
func put(ctx context.Context, k keeper, n Note, text []byte) (Note, error) {
	was, err := k.Read(ctx, n.id())
	if err != nil {
		return Note{}, err
	}
	written, err := k.Write(ctx, n.id(), was, text)
	if err != nil {
		return Note{}, err
	}
	e, err := k.Entry(ctx, written.ID)
	return describe(e), err
}

func write(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, writeParams, Note]{
		Verb: "write", Effect: op.Write,
		Summary: locale.Key("note-write"),
		Help:    locale.Key("note-write-help"),
		Params: func(p *writeParams) []op.Param {
			text := op.Flag("text", &p.Text, locale.Key("note-param-text")).Short('t').OrStdin()
			text.Required = true
			return []op.Param{noteParam(on, &p.Note), text}
		},
		Run: func(ctx context.Context, k keeper, p writeParams) (Note, error) {
			n, err := find(ctx, k, p.Note)
			if err != nil {
				return Note{}, err
			}
			return put(ctx, k, n, []byte(p.Text))
		},
		View: Note.line,
	})
}

func remove(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, string, Note]{
		Verb: "delete", Effect: op.Write,
		Summary: locale.Key("note-delete"),
		Params:  func(name *string) []op.Param { return []op.Param{noteParam(on, name)} },
		Run: func(ctx context.Context, k keeper, name string) (Note, error) {
			n, err := find(ctx, k, name)
			if err != nil {
				return Note{}, err
			}
			_, err = k.Delete(ctx, []notesapi.ID{n.id()})
			return n, err
		},
		View: Note.line,
	})
}

func pin(on op.Service[keeper], to bool) op.Operation {
	verb, summary := "pin", locale.Key("note-pin")
	if !to {
		verb, summary = "unpin", "note-unpin"
	}
	return op.New(on, op.Spec[keeper, string, Note]{
		Verb: verb, Effect: op.Write,
		Summary: summary,
		Params:  func(name *string) []op.Param { return []op.Param{noteParam(on, name)} },
		Run: func(ctx context.Context, k keeper, name string) (Note, error) {
			n, err := find(ctx, k, name)
			if err != nil {
				return Note{}, err
			}
			if _, err := k.Pin(ctx, []notesapi.ID{n.id()}, to); err != nil {
				return Note{}, err
			}
			n.Pinned = to
			return n, nil
		},
		View: Note.line,
	})
}

type moveParams struct{ Note, Folder string }

func move(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, moveParams, Note]{
		Verb: "move", Effect: op.Write,
		Summary: locale.Key("note-move"),
		Params: func(p *moveParams) []op.Param {
			return []op.Param{noteParam(on, &p.Note), op.OptionalArg("folder", &p.Folder, locale.Key("note-move-folder"))}
		},
		Run: func(ctx context.Context, k keeper, p moveParams) (Note, error) {
			n, err := find(ctx, k, p.Note)
			if err != nil {
				return Note{}, err
			}
			moved, err := k.Move(ctx, []notesapi.ID{n.id()}, p.Folder)
			if err != nil {
				return Note{}, err
			}
			e, err := k.Entry(ctx, moved.Notes[0].To)
			return describe(e), err
		},
		View: Note.line,
	})
}

// Version is a note as it once was.
type Version struct {
	Version int64 `json:"version"`
	// Written is when it became so.
	Written time.Time `json:"written"`
	Bytes   uint64    `json:"bytes"`
}

func versionFields() op.Fields[Version] {
	return op.Fields[Version]{
		{Label: "note-label-version", Value: func(v Version) op.Value { return op.Count(v.Version) }},
		{Label: "note-label-modified", Value: func(v Version) op.Value { return op.Time(v.Written.Local()) }},
		{Label: "note-label-size", Value: func(v Version) op.Value { return op.Bytes(v.Bytes) }},
	}
}

func versions(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, string, []Version]{
		Verb: "versions", Effect: op.Read,
		Summary: locale.Key("note-versions"),
		Params:  func(name *string) []op.Param { return []op.Param{noteParam(on, name)} },
		Run: func(ctx context.Context, k keeper, name string) ([]Version, error) {
			n, err := find(ctx, k, name)
			if err != nil {
				return nil, err
			}
			kept, err := k.Versions(ctx, n.id())
			out := make([]Version, len(kept))
			for i, v := range kept {
				out[i] = Version{Version: v.ID, Written: time.Unix(0, v.Written), Bytes: v.Bytes}
			}
			return out, err
		},
		View: versionFields().Table(locale.Key("note-versions-empty"), nil),
	})
}

func restore(on op.Service[keeper]) op.Operation {
	return op.New(on, op.Spec[keeper, versionParams, Note]{
		Verb: "restore", Effect: op.Write,
		Summary: locale.Key("note-restore"),
		Help:    locale.Key("note-restore-help"),
		Params: func(p *versionParams) []op.Param {
			return []op.Param{noteParam(on, &p.Note), op.Arg("version", &p.Version, locale.Key("note-restore-version"))}
		},
		Run: func(ctx context.Context, k keeper, p versionParams) (Note, error) {
			n, err := find(ctx, k, p.Note)
			if err != nil {
				return Note{}, err
			}
			if _, err := k.Restore(ctx, n.id(), p.Version); err != nil {
				return Note{}, err
			}
			e, err := k.Entry(ctx, n.id())
			return describe(e), err
		},
		View: Note.line,
	})
}

func watch(on op.Service[keeper]) op.Operation {
	return op.Watch(on, op.WatchSpec[keeper, op.None, []Note]{
		Verb:    "watch",
		Summary: locale.Key("note-watch"),
		Run:     func(ctx context.Context, k keeper, _ op.None) iter.Seq2[[]Note, error] { return follow(ctx, k) },
		View:    table("note-empty"),
	})
}
