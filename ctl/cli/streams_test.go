package cli_test

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/op"
)

// terminal is both ends of a pseudo-terminal of a size: what a person has
// before them, and what the program under test runs on.
func terminal(t *testing.T, size unix.Winsize) (person, program *os.File) {
	t.Helper()
	person, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = person.Close() })
	fd := int(person.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &size); err != nil {
		t.Fatal(err)
	}
	program, err = os.OpenFile("/dev/pts/"+strconv.Itoa(number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = program.Close() })
	return person, program
}

func TestWhatAnOutputCanShow(t *testing.T) {
	_, wide := terminal(t, unix.Winsize{Col: 132, Row: 40})
	_, unsized := terminal(t, unix.Winsize{})
	file, err := os.Create(t.TempDir() + "/out")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	for _, tc := range []struct {
		name string
		out  *os.File
		env  map[string]string
		want cli.Screen
	}{
		{"a terminal", wide, nil, cli.Screen{Terminal: true, Color: true, Width: 132}},
		{"a terminal of no size", unsized, nil, cli.Screen{Terminal: true, Color: true, Width: 80}},
		{"NO_COLOR", wide, map[string]string{"NO_COLOR": "1"}, cli.Screen{Terminal: true, Width: 132}},
		{"an empty NO_COLOR", wide, map[string]string{"NO_COLOR": ""}, cli.Screen{Terminal: true, Color: true, Width: 132}},
		{"a dumb terminal", wide, map[string]string{"TERM": "dumb"}, cli.Screen{Terminal: true, Width: 132}},
		{"a file", file, nil, cli.Screen{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.want.Writer = tc.out
			if got := cli.Standard(wide, tc.out, wide, func(name string) string { return tc.env[name] }).Out; got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
	noEnv := func(string) string { return "" }
	if !cli.Standard(wide, file, wide, noEnv).Interactive {
		t.Error("a person at a terminal cannot be asked")
	}
	if cli.Standard(file, wide, wide, noEnv).Interactive || cli.Standard(wide, wide, file, noEnv).Interactive {
		t.Error("a person who cannot answer, or cannot read the question, is asked")
	}
}

// TestATerminalIsAskedNothing holds lysctl to never querying the
// terminal: the reply would come among what the person types.
func TestATerminalIsAskedNothing(t *testing.T) {
	person, program := terminal(t, unix.Winsize{Col: 80, Row: 24})
	if _, err := person.WriteString("typed ahead\n"); err != nil {
		t.Fatal(err)
	}
	streams := cli.Standard(program, program, program, func(string) string { return "" })
	noun := demo(fullBasket())
	for _, args := range []string{"--help", "fruit list", "fruit lost"} {
		cli.Run(t.Context(), cli.Program{Name: "lysctl", Nouns: []op.Noun{noun}}, streams, strings.Fields(args))
	}
	buffer := make([]byte, 1<<16)
	n, err := program.Read(buffer)
	if err != nil || string(buffer[:n]) != "typed ahead\n" {
		t.Errorf("what was typed ahead is now %q, %v", buffer[:n], err)
	}
	n, err = person.Read(buffer)
	if err != nil {
		t.Fatal(err)
	}
	style := regexp.MustCompile("\x1b\\[[0-9;]+m")
	if shown := style.ReplaceAllString(string(buffer[:n]), ""); strings.Contains(shown, "\x1b") {
		t.Errorf("the terminal got an escape sequence that is no style: %q", shown)
	}
}
