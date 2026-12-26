package cli

import (
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/ctl/locale"
)

const fallbackWidth = 80

// Screen is an output and what it can show.
type Screen struct {
	io.Writer

	// Terminal says a person reads the output as it is written, so it is
	// laid out in columns; anything else gets plain lines to read by
	// program.
	Terminal bool
	// Color says the terminal takes styled text.
	Color bool
	// Width is the terminal's width in cells.
	Width int
}

// Streams is what a command reads and writes.
type Streams struct {
	In io.Reader
	// Interactive says a person can answer on In.
	Interactive bool
	// HideTyping keeps the terminal behind In from showing what is typed
	// until show is called; nil when In is no terminal.
	HideTyping func() (show func() error, err error)
	Out        Screen
	Err        Screen
}

// Standard is the streams of a process. It asks the kernel what they are
// and never the terminal itself, whose answer would have to be read from
// what the person is typing.
func Standard(in, out, err *os.File, getenv func(string) string) Streams {
	errors := screenOn(err, getenv)
	streams := Streams{In: in, Out: screenOn(out, getenv), Err: errors}
	if _, typed := terminalWidth(in); typed {
		streams.Interactive = errors.Terminal
		streams.HideTyping = func() (func() error, error) { return hideTyping(int(in.Fd())) }
	}
	return streams
}

// hideTyping turns the echo of the terminal off. A signal that ends the
// process while it is off turns it on again first, since the terminal
// outlives the process.
func hideTyping(terminal int) (show func() error, err error) {
	shown, err := unix.IoctlGetTermios(terminal, unix.TCGETS)
	if err != nil {
		return nil, locale.Wrap(err, "ctl-error-read-terminal")
	}
	hidden := *shown
	hidden.Lflag = hidden.Lflag&^unix.ECHO | unix.ECHONL
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	if err := unix.IoctlSetTermios(terminal, unix.TCSETS, &hidden); err != nil {
		signal.Stop(signals)
		return nil, locale.Wrap(err, "ctl-error-hide-typing")
	}
	over := make(chan struct{})
	ended := make(chan error, 1)
	go func() {
		var caught os.Signal
		select {
		case caught = <-signals:
		case <-over:
			select {
			case caught = <-signals:
			default:
			}
		}
		restored := unix.IoctlSetTermios(terminal, unix.TCSETS, shown)
		if number, ok := caught.(syscall.Signal); ok {
			signal.Reset(number)
			_ = syscall.Kill(os.Getpid(), number)
		}
		ended <- restored
	}()
	return func() error {
		signal.Stop(signals)
		close(over)
		if err := <-ended; err != nil {
			return locale.Wrap(err, "ctl-error-show-typing")
		}
		return nil
	}, nil
}

func screenOn(f *os.File, getenv func(string) string) Screen {
	width, terminal := terminalWidth(f)
	return Screen{
		Writer: f, Terminal: terminal, Width: width,
		Color: terminal && getenv("NO_COLOR") == "" && getenv("TERM") != "dumb",
	}
}

func terminalWidth(f *os.File) (width int, terminal bool) {
	size, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, false
	}
	if size.Col == 0 {
		return fallbackWidth, true
	}
	return int(size.Col), true
}
