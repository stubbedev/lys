// Package clitest runs lysctl commands in a test, on a noun over a fake
// service.
package clitest

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/golden"
)

// Service is a service that is there from the start: client.
func Service[S any](client S) op.Service[S] {
	return op.Service[S]{
		Name: locale.Verbatim("the fake service"), Provider: "a test",
		Dial: func(context.Context) (S, error) { return client, nil },
	}
}

// Console is what a command runs on. The zero Console is a script's: no
// input, and output into a pipe.
type Console struct {
	Input string
	// Interactive says a person typed Input.
	Interactive bool
	// StaysHidden is why the terminal cannot show what is typed again after a
	// secret, nil when it can.
	StaysHidden error
	// Width is that of the terminal the output goes to, 0 for no terminal.
	Width int
	Color bool
	// Words is the catalogue the command speaks, English when nil.
	Words *i18n.Loader
}

// Terminal is a person's console: 80 cells, in colour.
var Terminal = Console{Interactive: true, Width: 80, Color: true}

// Outcome is what a command did.
type Outcome struct {
	Status int
	Out    string
	Err    string
}

// Run runs `lysctl args...` on the console.
func (c Console) Run(noun op.Noun, args ...string) Outcome {
	return c.RunAs(noun, append([]string{identity.Name}, args...)...)
}

// RunAs runs the command line argv, lysctl called by its first word.
func (c Console) RunAs(noun op.Noun, argv ...string) Outcome {
	var out, errs bytes.Buffer
	screen := cli.Screen{Terminal: c.Width > 0, Color: c.Color, Width: c.Width}
	streams := cli.Streams{In: strings.NewReader(c.Input), Interactive: c.Interactive, Out: screen, Err: screen}
	streams.Out.Writer, streams.Err.Writer = &out, &errs
	if c.Interactive {
		streams.HideTyping = func() (func() error, error) { return func() error { return c.StaysHidden }, nil }
	}
	words := c.Words
	if words == nil {
		words = locale.English()
	}
	program := cli.Program{Name: identity.Name, Summary: identity.Summary, Version: "1.2.3", Nouns: []op.Noun{noun}, Words: words}
	status := cli.RunAs(context.Background(), program, streams, argv)
	return Outcome{Status: status, Out: out.String(), Err: errs.String()}
}

// Run runs `lysctl args...` as a script does.
func Run(noun op.Noun, args ...string) Outcome { return Console{}.Run(noun, args...) }

// Golden compares got with the file testdata/name, which a run with
// UPDATE_GOLDEN=1 writes.
func Golden(t testing.TB, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if golden.Update() {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("make the directory of %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // a golden of the test that names it
	if err != nil {
		t.Fatalf("read the golden: %v", err)
	}
	if got != string(want) {
		t.Errorf("%s\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}
