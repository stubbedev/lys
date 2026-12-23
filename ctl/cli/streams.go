package cli

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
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
	Out         Screen
	Err         Screen
}

// Standard is the streams of a process. It asks the kernel what they are
// and never the terminal itself, whose answer would have to be read from
// what the person is typing.
func Standard(in, out, err *os.File, getenv func(string) string) Streams {
	errors := screenOn(err, getenv)
	_, typed := terminalWidth(in)
	return Streams{In: in, Interactive: typed && errors.Terminal, Out: screenOn(out, getenv), Err: errors}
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
