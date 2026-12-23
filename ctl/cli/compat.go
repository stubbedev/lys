package cli

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
)

// RunAs is Run for a whole command line, its first word included: that of a
// program one of the nouns stands in for runs as that program does.
func RunAs(ctx context.Context, p Program, streams Streams, argv []string) int {
	called := filepath.Base(argv[0])
	for _, noun := range p.Nouns {
		if noun.Compat != nil && noun.Compat.Program == called {
			return noun.Compat.Run(ctx, invocation(called, streams, argv[1:]))
		}
	}
	return Run(ctx, p, streams, argv[1:])
}

func invocation(name string, streams Streams, args []string) op.Invocation {
	return op.Invocation{Name: name, Args: args, In: streams.In, Out: streams.Out, Err: streams.Err}
}

// borrowed is what runs args, a noun and options of the program it stands
// in for; nil for a command line of this one.
func (p Program) borrowed(args []string) *op.Compat {
	if len(args) < 2 || !isBorrowed(args[1]) {
		return nil
	}
	for _, noun := range p.Nouns {
		if noun.Name == args[0] {
			return noun.Compat
		}
	}
	return nil
}

// isBorrowed tells an option of another program, which one dash leads, from
// a noun's own: the long ones and -h.
func isBorrowed(option string) bool {
	return len(option) > 1 && option[0] == '-' && !strings.HasPrefix(option, "--") && option != "-h"
}
