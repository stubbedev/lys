// Package switched is the part that operations on something that is on or
// off share: one command prints it, turns it on or off, or switches between
// the two.
package switched

import (
	"context"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

// Param is the state to switch to; nil prints the current one.
func Param(into **op.Switch, help locale.Text) op.Param { return op.OptionalArg("state", into, help) }

// Change is the state once to is done, with write when it takes one. read
// is asked only when the answer depends on it.
func Change(ctx context.Context, to *op.Switch, read func(context.Context) (bool, error), write func(context.Context, bool) error) (bool, error) {
	if to != nil && *to != op.Toggle {
		on := *to == op.On
		return on, write(ctx, on)
	}
	on, err := read(ctx)
	if err != nil || to == nil {
		return on, err
	}
	return !on, write(ctx, !on)
}

// Value is the state as a person reads it.
func Value(on bool) op.Value {
	if on {
		return op.Message(locale.Key("ctl-on")).In(op.Good)
	}
	return op.Message(locale.Key("ctl-off")).In(op.Muted)
}
