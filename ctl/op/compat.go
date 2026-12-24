package op

import (
	"context"
	"io"

	"github.com/stubbedev/lys/ctl/locale"
)

// Compat is another program whose command line a noun takes too: after the
// noun, as in `lysctl launcher -dmenu`, and from a link to this program that
// has the other's name.
type Compat struct {
	// Program is the name of the other program.
	Program string
	// Help says what its command line does here.
	Help locale.Text
	// Run runs the command line and returns its exit status, one of the
	// other program's.
	Run func(context.Context, Invocation) int
}

// Invocation is a command line of another program, as it was typed.
type Invocation struct {
	// Name is what it was called by.
	Name string
	Args []string
	In   io.Reader
	Out  io.Writer
	Err  io.Writer
}
