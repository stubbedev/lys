package bridge

import (
	"context"
	"strings"
	"sync"

	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/lib/posixsh"
)

// maxShown is how much of what a command of the user writes is kept.
const maxShown = 256 << 10

// Shell runs a command of the user in a folder, and tells what it wrote as it
// comes.
type Shell interface {
	Run(ctx context.Context, dir string, env []string, command string, wrote func(string)) (output string, exit int, err error)
}

// POSIXShell runs commands with the shell of the system.
type POSIXShell struct{}

// written keeps what a command wrote.
type written struct {
	mu   sync.Mutex
	all  strings.Builder
	tell func(string)
}

func (w *written) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := maxShown - w.all.Len(); room > 0 {
		some := string(data[:min(room, len(data))])
		w.all.WriteString(some)
		w.tell(some)
	}
	return len(data), nil
}

// Run implements Shell.
func (POSIXShell) Run(ctx context.Context, dir string, env []string, command string, wrote func(string)) (output string, exit int, err error) {
	out := &written{tell: wrote}
	exit, err = process.RunTo(ctx, process.Command{Path: posixsh.Path, Args: []string{"-c", command}, Dir: dir, Env: env}, strings.NewReader(""), out, out)
	out.mu.Lock()
	defer out.mu.Unlock()
	return out.all.String(), exit, err
}
