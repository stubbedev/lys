package process

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
)

// Ended is what a program that ran to its end left.
type Ended struct {
	// Exit is its status, Signalled for one that a signal ended.
	Exit int
	Out  []byte
	// Said is the end of what it wrote to its error output.
	Said string
}

// ErrLong is a program that wrote more than it may.
type ErrLong struct{ Most int }

func (e ErrLong) Error() string { return fmt.Sprintf("it wrote more than %d bytes", e.Most) }

// head keeps the beginning of what is written to it.
type head struct {
	kept bytes.Buffer
	most int
	over bool
}

func (h *head) Write(data []byte) (int, error) {
	room := h.most - h.kept.Len()
	h.over = h.over || len(data) > room
	h.kept.Write(data[:min(room, len(data))])
	return len(data), nil
}

// Run runs a program with in as its input, until it ends or ctx does, which
// ends it with all that it started. It may write most bytes to its output.
func Run(ctx context.Context, c Command, in []byte, most int) (Ended, error) {
	out, said := head{most: most}, tail{}
	exit, err := RunTo(ctx, c, bytes.NewReader(in), &out, &said)
	if err != nil {
		return Ended{}, err
	}
	if out.over {
		return Ended{}, ErrLong{most}
	}
	return Ended{Exit: exit, Out: out.kept.Bytes(), Said: said.text()}, nil
}

// RunTo is Run for a program whose output goes to out and said as it comes. It
// gives the status that the program ended with.
func RunTo(ctx context.Context, c Command, in io.Reader, out, said io.Writer) (exit int, err error) {
	cmd := exec.Command(c.Path, c.Args...) //nolint:gosec // The user configured or allowed the program.
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = c.Dir, c.Env, in, out, said
	group, err := Start(cmd, func() {})
	if err != nil {
		return 0, fmt.Errorf("start %s: %w", c.Path, err)
	}
	select {
	case <-group.Ended():
		return group.Exit(), nil
	case <-ctx.Done():
		group.Stop(group.Interrupt)
		return Signalled, context.Cause(ctx)
	}
}
