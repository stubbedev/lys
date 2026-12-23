// Package rofi is rofi's command line over the running shell's launcher: its
// flags, its output and its exit statuses.
package rofi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/shell/service/launcheripc"
)

// Program is the name that a link to a lys command has to take rofi's
// command line.
const Program = "rofi"

// refused is rofi's exit status for a menu that was cancelled, and for one
// that could not be shown.
const refused = 1

// Command is rofi's command line under the name it is called by.
type Command struct{ Name string }

func (c Command) warn(stderr io.Writer, format string, args ...any) {
	fmt.Fprintf(stderr, c.Name+": "+format+"\n", args...)
}

// errNothingToShow is a session request with no mode, dmenu, or -e.
var errNothingToShow = errors.New("nothing to show: pass -show <mode>, -dmenu, or -e <message>")

// Run does what args ask and returns the exit status: rofi's 0 accept, 1
// cancel, 10-28 kb-custom-N, and 1 for what fails. The end of ctx cancels
// the menu.
func (c Command) Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	inv, err := c.parse(args, stderr)
	switch o := inv.options; {
	case err != nil:
	case inv.local != localNone:
		if err = c.local(inv.local, stdout); err == nil {
			return 0
		}
	case o.Mode == nil && !o.Dmenu && o.ErrorMessage == nil && o.Modes == nil:
		err = errNothingToShow
	}
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return refused
	}
	return c.session(ctx, inv, stdin, stdout, stderr)
}

// session drives one session: stream rows (dmenu), await the terminal
// frame, print it rofi-style, return the code.
func (c Command) session(ctx context.Context, inv invocation, stdin io.Reader, stdout, stderr io.Writer) int {
	client, err := launcheripc.Open(inv.options, inv.replace)
	if err != nil {
		c.warn(stderr, "%v", err)
		return refused
	}
	// The write half stays open for the whole session, dmenu included:
	// closing it is the EOF the shell reads as the client dying.
	defer func() { _ = client.Close() }()
	if inv.options.Dmenu {
		go func() {
			rows, err := readRows(inv, stdin)
			if err != nil {
				c.warn(stderr, "reading input failed: %v", err)
			}
			pumpRows(client, rows)
		}()
	}
	f, err := client.Outcome(ctx)
	switch {
	case errors.Is(err, launcheripc.ErrDisconnected), ctx.Err() != nil:
		return refused
	case err != nil:
		c.warn(stderr, "%v", err)
		return refused
	}
	switch f.Type {
	case launcheripc.FrameBusy:
		c.warn(stderr, "another session is active (use -replace)")
		return refused
	case launcheripc.FrameResult:
		prompt := ""
		if inv.options.Prompt != nil {
			prompt = *inv.options.Prompt
		}
		printResult(stdout, inv.format, f, prompt)
		return f.Code
	case launcheripc.FrameCancelled:
		return f.Code
	case launcheripc.FrameDump:
		for _, item := range f.Items {
			fmt.Fprintln(stdout, item)
		}
		return 0
	default:
		c.warn(stderr, "launcher socket protocol error: unexpected frame %q", f.Type)
		return refused
	}
}

// readRows reads the dmenu rows, from -input or stdin, split on the
// separator.
func readRows(inv invocation, stdin io.Reader) ([]string, error) {
	var raw []byte
	var err error
	if inv.inputFile != nil {
		raw, err = os.ReadFile(*inv.inputFile)
	} else {
		raw, err = io.ReadAll(stdin)
	}
	if err != nil {
		return nil, err
	}
	separator := "\n"
	if inv.rowSeparator != nil {
		separator = *inv.rowSeparator
	}
	return splitRows(string(raw), separator), nil
}

// pumpRows streams rows in chunks, then rows-done. The writer is
// deliberately left open afterwards.
func pumpRows(client *launcheripc.Client, rows []string) {
	for start := 0; start < len(rows); start += launcheripc.RowChunk {
		end := min(start+launcheripc.RowChunk, len(rows))
		if client.SendRows(rows[start:end]) != nil {
			return
		}
	}
	_ = client.FinishRows()
}

// splitRows splits the input on -sep (\n, \0, \t spelled escaped are
// the chars); a trailing separator's empty phantom row is dropped.
func splitRows(raw, separator string) []string {
	switch separator {
	case `\n`:
		separator = "\n"
	case `\0`:
		separator = "\x00"
	case `\t`:
		separator = "\t"
	}
	rows := strings.Split(raw, separator)
	if rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

// printResult is rofi -format: s text, i 0-based index, d
// 1-based, q quoted text, p prompt, f filter, F quoted filter. The
// filter and prompt formats still print once when nothing was selected.
func printResult(w io.Writer, format string, result launcheripc.ServerFrame, prompt string) {
	field, ok := rofiFields[format]
	if !ok {
		field = rofiFields["s"]
	}
	for _, row := range result.Selected {
		fmt.Fprintln(w, field.of(row, result.Filter, prompt))
	}
	if len(result.Selected) == 0 && field.rowless {
		fmt.Fprintln(w, field.of(launcheripc.Selected{}, result.Filter, prompt))
	}
}

// rofiField is what a -format prints of a selected row, the session's
// filter and its prompt; a rowless one prints once with no row too.
type rofiField struct {
	of      func(row launcheripc.Selected, filter, prompt string) string
	rowless bool
}

// rofiFields are the -format letters; any other prints the text.
var rofiFields = map[string]rofiField{
	"s": {of: func(row launcheripc.Selected, _, _ string) string { return row.Text }},
	"i": {of: func(row launcheripc.Selected, _, _ string) string { return strconv.FormatInt(row.Index, 10) }},
	"d": {of: func(row launcheripc.Selected, _, _ string) string { return strconv.FormatInt(row.Index+1, 10) }},
	"q": {of: func(row launcheripc.Selected, _, _ string) string { return shlex.MustQuote(row.Text) }},
	"p": {of: func(_ launcheripc.Selected, _, prompt string) string { return prompt }, rowless: true},
	"f": {of: func(_ launcheripc.Selected, filter, _ string) string { return filter }, rowless: true},
	"F": {of: func(_ launcheripc.Selected, filter, _ string) string { return shlex.MustQuote(filter) }, rowless: true},
}
