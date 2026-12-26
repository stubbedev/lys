package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// The bounds of a list script's rows: how many it lists, and how long a
// line and a preview's text may be.
const (
	scriptRowsMax        = flatRowCap
	scriptLineMaxBytes   = 1 << 10
	scriptPreviewMaxByte = 64 << 10
)

// filterLevel is a list script's level: its rows for each query.
func (s *Scripts) filterLevel(sc Script) *Level {
	return &Level{Title: sc.Title, Placeholder: shelllocale.T("launcher-script-search", i18n.Str("script", sc.Title)), Providers: []Provider{&scriptFilter{s: s, sc: sc}}}
}

// scriptFilter runs a list script with the query, once it has rested,
// and lists the rows it prints. A run the query or the panel's end
// overtakes is ended with everything it started.
type scriptFilter struct {
	s  *Scripts
	sc Script
}

func (*scriptFilter) Spec() Spec { return Spec{Section: SectionNone} }

// AsksEmpty implements EmptyQuerier: the script lists rows before
// anything is typed.
func (*scriptFilter) AsksEmpty() {}

// Query implements Querier: the empty query at once, any other once it
// rested; a run that fails or prints no valid rows shows a row saying
// why, with the script's stderr in the pane.
func (f *scriptFilter) Query(ctx context.Context, query string, publish func([]Entry)) {
	if query != "" && !f.s.d.After(ctx, scriptFilterSettle) {
		return
	}
	run, err := runScript(ctx, callList, []string{f.sc.Path, query})
	if ctx.Err() != nil {
		return
	}
	if err == nil {
		var rows []Entry
		if rows, err = parseScriptRows(f.sc, run.stdout); err == nil {
			publish(rows)
			return
		}
		err = fmt.Errorf("%w: %w", errScriptRows, err)
	}
	log.Printf("launcher: script %s: %v", f.sc.Title, err)
	publish([]Entry{scriptFailureEntry(f.sc, err, run.stderr)})
}

// errScriptRows is a list script's output that is no rows the launcher
// can read.
var errScriptRows = errors.New("the script printed no rows the launcher reads")

// scriptFailure is a failure row's data: what it says.
type scriptFailure struct{ text string }

// scriptFailureEntry is the row saying sc failed, with what went wrong
// in the launcher's words as its subtitle and, in the pane, that and the
// script's own stderr; the error itself goes to the log.
func scriptFailureEntry(sc Script, err error, stderr string) Entry {
	summary := scriptFailureSummary(err)
	text := summary
	if stderr != "" {
		text += "\n\n" + stderr
	}
	return Entry{
		ID: "script-failure", Title: shelllocale.T("launcher-script-failed", i18n.Str("script", sc.Title)), Subtitle: summary,
		Icon: launcher.IconName(symbolic.Failed), Preview: launcher.Preview{Text: text}, Data: scriptFailure{text: text},
	}
}

// scriptFailureSummary says what kind of failure err is.
func scriptFailureSummary(err error) string {
	var exit *exec.ExitError
	switch {
	case errors.Is(err, errScriptRows):
		return shelllocale.T("launcher-script-failed-rows")
	case errors.Is(err, errScriptOutputTooLong):
		return shelllocale.T("launcher-script-failed-too-long")
	case errors.Is(err, context.DeadlineExceeded):
		return shelllocale.T("launcher-script-failed-timeout", i18n.Int("seconds", int64(scriptRunTimeout/time.Second)))
	case errors.As(err, &exit) && exit.ExitCode() >= 0:
		return shelllocale.T("launcher-script-failed-status", i18n.Int("status", int64(exit.ExitCode())))
	}
	return shelllocale.T("launcher-script-failed-run")
}

// firstLine is text up to its first line break.
func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// Actions implements Provider: a row's own actions, the first the
// default; a failure's Copy Error.
func (f *scriptFilter) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case scriptRow:
		out := make([]Action, len(d.actions))
		for i, a := range d.actions {
			out[i] = Action{Title: a.title, Icon: a.kind.icon, Run: func(ctx context.Context) Outcome { return a.kind.run(ctx, f, a.arg) }}
		}
		return out
	case scriptFailure:
		return []Action{copyAction(shelllocale.T("launcher-action-copy-error"), d.text)}
	}
	return nil
}

// The rows a list script prints, as JSON:
//
//	{"items": [{"title": "…", "subtitle": "…", "icon": "…", "arg": "…",
//	  "preview": {"markdown": "…"}, "actions": [{"title": "…", "type": "copy", "arg": "…"}]}]}
//
// Unknown fields are refused, so a typo shows rather than being dropped.
type (
	scriptRowsJSON struct {
		Items []scriptItemJSON `json:"items"`
	}
	scriptItemJSON struct {
		Title    string             `json:"title"`
		Subtitle string             `json:"subtitle"`
		Icon     string             `json:"icon"`
		Arg      string             `json:"arg"`
		Preview  *scriptPreviewJSON `json:"preview"`
		Actions  []scriptActionJSON `json:"actions"`
	}
	scriptPreviewJSON struct {
		Text     string `json:"text"`
		Markdown string `json:"markdown"`
		Image    string `json:"image"`
	}
	scriptActionJSON struct {
		Title string `json:"title"`
		Type  string `json:"type"`
		Arg   string `json:"arg"`
	}
)

// scriptRow is a row's data: its actions, validated.
type scriptRow struct{ actions []scriptRowAction }

// scriptRowAction is one action of a row: its title, kind and argument.
type scriptRowAction struct {
	title string
	kind  *rowActionKind
	arg   string
}

// rowActionKind is a kind of action a row's JSON names by word: its
// default title, its icon, whether its argument must be a link or a
// path, and what it does.
type rowActionKind struct {
	word, titleKey, icon string
	target               bool
	run                  func(ctx context.Context, f *scriptFilter, arg string) Outcome
}

// copyRowAction is what a row that names no actions has.
var copyRowAction = &rowActionKind{word: "copy", titleKey: "launcher-action-copy", icon: symbolic.Copy, run: func(_ context.Context, _ *scriptFilter, arg string) Outcome {
	return Copy{Text: arg}
}}

// rowActionKinds are the kinds of action a row may have.
var rowActionKinds = []*rowActionKind{
	copyRowAction,
	{word: "paste", titleKey: "launcher-action-paste", icon: symbolic.Clipboard, run: func(_ context.Context, _ *scriptFilter, arg string) Outcome {
		return Type{Text: arg}
	}},
	{word: "open", titleKey: "launcher-action-open", icon: symbolic.Open, target: true, run: func(_ context.Context, f *scriptFilter, arg string) Outcome {
		if filepath.IsAbs(arg) {
			if gone := pathGone(arg); gone != nil {
				return gone
			}
		}
		return f.s.d.Env.open(shelllocale.T("launcher-action-open"), arg)
	}},
	{word: "query", titleKey: "launcher-action-search", icon: symbolic.Search, run: func(_ context.Context, _ *scriptFilter, arg string) Outcome {
		return SetQuery{Text: arg}
	}},
	{word: "run", titleKey: "launcher-action-run", icon: symbolic.Play, run: func(ctx context.Context, f *scriptFilter, arg string) Outcome {
		if gone := pathGone(f.sc.Path); gone != nil {
			return gone
		}
		if _, err := runScript(ctx, callAction, []string{f.sc.Path, arg}); err != nil {
			return failed(f.sc.Title, err)
		}
		return Close{}
	}},
}

// rowActionKindOf is the kind word names.
func rowActionKindOf(word string) (*rowActionKind, error) {
	for _, k := range rowActionKinds {
		if k.word == word {
			return k, nil
		}
	}
	names := make([]string, len(rowActionKinds))
	for i, k := range rowActionKinds {
		names[i] = k.word
	}
	return nil, fmt.Errorf("type %q is none of %s", word, strings.Join(names, ", "))
}

// parseScriptRows reads what sc printed as its rows, refusing the whole
// list for any row it cannot take: output that is no JSON of the shape
// above, too many rows, a line too long or holding a line break, a
// relative icon or image path, a preview naming more or less than one
// thing, or an action of no known type. A row without actions copies its
// argument, else its title.
func parseScriptRows(sc Script, out []byte) ([]Entry, error) {
	dec := json.NewDecoder(bytes.NewReader(out))
	dec.DisallowUnknownFields()
	var parsed scriptRowsJSON
	if err := dec.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("read the rows %s printed: %w", sc.Title, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read the rows %s printed: more follows the rows", sc.Title)
	}
	if len(parsed.Items) > scriptRowsMax {
		return nil, fmt.Errorf("%s printed %d rows, more than %d", sc.Title, len(parsed.Items), scriptRowsMax)
	}
	rows := make([]Entry, len(parsed.Items))
	for i, item := range parsed.Items {
		row, err := scriptRowEntry(sc, i, item)
		if err != nil {
			return nil, fmt.Errorf("row %d %s printed: %w", i+1, sc.Title, err)
		}
		rows[i] = row
	}
	return rows, nil
}

// scriptRowEntry is item, row i, as a row.
func scriptRowEntry(sc Script, i int, item scriptItemJSON) (Entry, error) {
	if item.Title == "" {
		return Entry{}, errors.New("no title")
	}
	for _, line := range []string{item.Title, item.Subtitle, item.Icon, item.Arg} {
		if err := checkLine(line); err != nil {
			return Entry{}, err
		}
	}
	icon, err := scriptRowIcon(sc, item.Icon)
	if err != nil {
		return Entry{}, err
	}
	preview, err := scriptRowPreview(item.Preview)
	if err != nil {
		return Entry{}, err
	}
	actions, err := scriptRowActions(item)
	if err != nil {
		return Entry{}, err
	}
	return Entry{
		ID: "script-row:" + strconv.Itoa(i), Title: item.Title, Subtitle: item.Subtitle, Icon: icon, Preview: preview,
		LargeType: largeType(item.Arg), Data: scriptRow{actions: actions},
	}, nil
}

// checkLine refuses a line too long or holding a line break.
func checkLine(line string) error {
	if len(line) > scriptLineMaxBytes {
		return fmt.Errorf("a line of %d bytes, more than %d", len(line), scriptLineMaxBytes)
	}
	if strings.ContainsAny(line, "\n\r") {
		return fmt.Errorf("a line break in %q", line)
	}
	return nil
}

// scriptRowIcon is a row's icon: a theme icon's name, an absolute file,
// or sc's own for none.
func scriptRowIcon(sc Script, icon string) (launcher.Icon, error) {
	if icon == "" {
		return scriptEntry(sc, "").Icon, nil
	}
	if strings.Contains(icon, "/") && !filepath.IsAbs(icon) {
		var none launcher.Icon
		return none, fmt.Errorf("the icon %q is neither a name nor an absolute path", icon)
	}
	return appIcon(icon, icon), nil
}

// scriptRowPreview is a row's pane: its text as it is, its Markdown laid
// out, or the image at an absolute path; none for no preview.
func scriptRowPreview(p *scriptPreviewJSON) (launcher.Preview, error) {
	if p == nil {
		return launcher.Preview{}, nil
	}
	given := 0
	for _, v := range []string{p.Text, p.Markdown, p.Image} {
		if v != "" {
			given++
		}
		if len(v) > scriptPreviewMaxByte {
			return launcher.Preview{}, fmt.Errorf("a preview of %d bytes, more than %d", len(v), scriptPreviewMaxByte)
		}
	}
	switch {
	case given != 1:
		return launcher.Preview{}, errors.New("a preview names one of text, markdown or image")
	case p.Text != "":
		return launcher.Preview{Text: p.Text}, nil
	case p.Markdown != "":
		return markdownPreview(p.Markdown), nil
	case !filepath.IsAbs(p.Image):
		return launcher.Preview{}, fmt.Errorf("the image %q is no absolute path", p.Image)
	}
	return launcher.Preview{Path: p.Image}, nil
}

// scriptRowActions are item's actions, or Copy of its argument, else its
// title, for none.
func scriptRowActions(item scriptItemJSON) ([]scriptRowAction, error) {
	if len(item.Actions) == 0 {
		arg := item.Arg
		if arg == "" {
			arg = item.Title
		}
		return []scriptRowAction{{title: shelllocale.T(copyRowAction.titleKey), kind: copyRowAction, arg: arg}}, nil
	}
	out := make([]scriptRowAction, len(item.Actions))
	for i, a := range item.Actions {
		kind, err := rowActionKindOf(a.Type)
		if err != nil {
			return nil, fmt.Errorf("action %d: %w", i+1, err)
		}
		arg := a.Arg
		if arg == "" {
			arg = item.Arg
		}
		for _, line := range []string{a.Title, arg} {
			if err := checkLine(line); err != nil {
				return nil, fmt.Errorf("action %d: %w", i+1, err)
			}
		}
		if kind.target {
			if err := checkTarget(arg); err != nil {
				return nil, fmt.Errorf("action %d: %w", i+1, err)
			}
		}
		title := a.Title
		if title == "" {
			title = shelllocale.T(kind.titleKey)
		}
		out[i] = scriptRowAction{title: title, kind: kind, arg: arg}
	}
	return out, nil
}

// checkTarget refuses an argument to open that is neither an absolute
// path nor a link with a scheme.
func checkTarget(arg string) error {
	if filepath.IsAbs(arg) {
		return nil
	}
	if u, err := url.Parse(arg); err == nil && u.Scheme != "" {
		return nil
	}
	return fmt.Errorf("%q to open is neither an absolute path nor a link", arg)
}
