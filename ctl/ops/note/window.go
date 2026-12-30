package note

import (
	"context"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/notes/notesapi"
)

// window is what the operations ask of the Notes window.
type window interface {
	Open(ctx context.Context, id notesapi.ID, token string) error
	OpenSmall(ctx context.Context, id notesapi.ID, token string) error
	Write(ctx context.Context, token string) error
	WriteSmall(ctx context.Context, token string) error
}

// shown is the window and the notes there are to show in it.
type shown struct {
	keeper
	window window
}

func onNotesClient1(c *dial.Connections) op.Service[shown] {
	return dial.Session(c, dial.Identity{Name: locale.Key("note-client-service"), Provider: notesapi.ClientProgram}, func(conn *dbus.Conn) shown {
		return shown{keeper: notesapi.NewClient(conn), window: notesapi.NewApp(conn)}
	})
}

func inWindow[R any](R) op.Document { return op.Answer(op.Message(locale.Key("note-opened"))) }

type openParams struct {
	Note  string
	Small bool
}

func open(on op.Service[keeper], in op.Service[shown]) op.Operation {
	return op.New(in, op.Spec[shown, openParams, Note]{
		Verb: "open", Effect: op.Write,
		Summary: locale.Key("note-open"),
		Params: func(p *openParams) []op.Param {
			return []op.Param{noteParam(on, &p.Note), op.Flag("small", &p.Small, locale.Key("note-param-small"))}
		},
		Run: func(ctx context.Context, s shown, p openParams) (Note, error) {
			n, err := find(ctx, s, p.Note)
			if err != nil {
				return Note{}, err
			}
			if p.Small {
				return n, s.window.OpenSmall(ctx, n.id(), "")
			}
			return n, s.window.Open(ctx, n.id(), "")
		},
		View: inWindow[Note],
	})
}

func compose(in op.Service[shown]) op.Operation {
	return op.New(in, op.Spec[shown, bool, op.None]{
		Verb: "compose", Effect: op.Write,
		Summary:  locale.Key("note-compose"),
		Examples: []op.Example{{Args: "--small", Does: locale.Key("note-compose-example")}},
		Params: func(small *bool) []op.Param {
			return []op.Param{op.Flag("small", small, locale.Key("note-param-small"))}
		},
		Run: func(ctx context.Context, s shown, small bool) (op.None, error) {
			if small {
				return op.None{}, s.window.WriteSmall(ctx, "")
			}
			return op.None{}, s.window.Write(ctx, "")
		},
		View: inWindow[op.None],
	})
}
