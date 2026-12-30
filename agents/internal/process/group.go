// Package process runs the programs of the agents: a command with all that it
// starts, and a server that is spoken with over its input and output.
package process

import (
	"os/exec"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	// afterwards is how long what a program left running may hold its output
	// open once the program itself ended.
	afterwards = time.Second
	// A program that did not heed the first word is told to end after
	// endAfter, and killed after killAfter more.
	endAfter  = time.Second
	killAfter = 2 * time.Second
)

// Group is a program that runs with all that it started and that stayed in
// its process group.
type Group struct {
	cmd      *exec.Cmd
	ended    chan struct{}
	stopping sync.Once
}

// Start starts cmd in a process group of its own. When it ends, what is left
// of the group is killed, and last is called before Ended says so.
func Start(cmd *exec.Cmd, last func()) (*Group, error) {
	return start(cmd, syscall.SysProcAttr{Setpgid: true}, last)
}

func start(cmd *exec.Cmd, leads syscall.SysProcAttr, last func()) (*Group, error) {
	cmd.SysProcAttr = &leads
	cmd.WaitDelay = afterwards
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	g := &Group{cmd: cmd, ended: make(chan struct{})}
	go func() {
		defer close(g.ended)
		_ = cmd.Wait()
		g.signal(unix.SIGKILL)
		last()
	}()
	return g, nil
}

// Ended is closed once the program ended.
func (g *Group) Ended() <-chan struct{} { return g.ended }

// Signalled is the status of a program that a signal ended.
const Signalled = -1

// Exit is the status the program ended with. It is there once Ended is
// closed.
func (g *Group) Exit() int { return g.cmd.ProcessState.ExitCode() }

func (g *Group) signal(s unix.Signal) { _ = unix.Kill(-g.cmd.Process.Pid, s) }

// Interrupt asks the program to stop as Ctrl+C does. A shell misses it while
// it starts a program.
func (g *Group) Interrupt() { g.signal(unix.SIGINT) }

func (g *Group) endsIn(d time.Duration) bool {
	select {
	case <-g.ended:
		return true
	case <-time.After(d):
		return false
	}
}

// Stop ends the program and waits until it has: ask asks it to, and a signal
// does when it does not heed that.
func (g *Group) Stop(ask func()) {
	g.stopping.Do(func() {
		ask()
		if g.endsIn(endAfter) {
			return
		}
		g.signal(unix.SIGTERM)
		if !g.endsIn(killAfter) {
			g.signal(unix.SIGKILL)
		}
	})
	<-g.ended
}
