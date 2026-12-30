// Package undoing is how operations say what takes their change back, and the
// operation that does.
package undoing

import (
	"context"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

const verb = "undo"

// Change is what the undo operation of a noun takes a change back by, once and
// for as long as the service that made it runs.
type Change[Token ~string] struct {
	Undo Token `json:"undo"`
}

// Undoes implements op.Undoer.
func (Change[Token]) Undoes() op.Undoes { return op.Always }

// By says how the change is taken back with the undo operation of noun.
func (c Change[Token]) By(noun string) op.Line {
	return op.Line{op.Message(locale.Key("ctl-to-undo")), op.Text("lysctl " + noun + " " + verb + " " + string(c.Undo)).In(op.Muted)}
}

// Operation takes a change back that program keeps. That is a change too, and
// takenBack says how it is.
func Operation[S any, Token ~string](
	on op.Service[S], program string, undo func(S, context.Context, Token) (Token, error), takenBack func(Change[Token]) op.Line,
) op.Operation {
	return op.New(on, op.Spec[S, string, Change[Token]]{
		Verb: verb, Effect: op.Write,
		Summary: locale.Key("ctl-undo"),
		Help:    locale.Say("ctl-undo-help", locale.Str("program", program)),
		Params: func(token *string) []op.Param {
			return []op.Param{op.Arg("change", token, locale.Key("ctl-undo-change"))}
		},
		Run: func(ctx context.Context, s S, token string) (Change[Token], error) {
			again, err := undo(s, ctx, Token(token))
			return Change[Token]{Undo: again}, err
		},
		View: func(c Change[Token]) op.Document { return op.Document{takenBack(c)} },
	})
}
