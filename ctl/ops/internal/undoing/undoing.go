// Package undoing is how operations say what takes their change back, and the
// operation that does.
package undoing

import (
	"context"
	"errors"
	"slices"
	"strings"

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
func (c Change[Token]) By(noun string) op.Line { return by(noun, c.Undo) }

func by[Token ~string](noun string, tokens ...Token) op.Line {
	commands := make([]string, len(tokens))
	for i, token := range tokens {
		commands[i] = "lysctl " + noun + " " + verb + " " + string(token)
	}
	return op.Line{op.Message(locale.Key("ctl-to-undo")), op.Text(strings.Join(commands, " && ")).In(op.Muted)}
}

// Changes is what the undo operation takes several changes back by, that one
// operation made one after another.
type Changes[Token ~string] struct {
	Change[Token]
	// Then takes back what was changed before that, in this order.
	Then []Token `json:"undo_then,omitempty"`
}

// Undoes implements op.Undoer.
func (Changes[Token]) Undoes() op.Undoes { return op.Sometimes }

// After is a document that then says how the changes are taken back, unless there
// were none.
func (c Changes[Token]) After(d op.Document, noun string) op.Document {
	if c.Undo == "" {
		return d
	}
	return append(d, by(noun, slices.Concat([]Token{c.Undo}, c.Then)...))
}

// All makes changes one after another, or none of them: where one fails, undo
// takes back those before it.
func All[Token ~string](ctx context.Context, undo func(context.Context, Token) (Token, error), changes ...func(context.Context) (Token, error)) (Changes[Token], error) {
	var made []Token
	for _, change := range changes {
		token, err := change(ctx)
		if err != nil {
			for _, before := range made {
				if _, back := undo(context.WithoutCancel(ctx), before); back != nil {
					err = errors.Join(err, back)
				}
			}
			return Changes[Token]{}, err
		}
		made = slices.Insert(made, 0, token)
	}
	if len(made) == 0 {
		return Changes[Token]{}, nil
	}
	return Changes[Token]{Undo: made[0], Then: made[1:]}, nil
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
