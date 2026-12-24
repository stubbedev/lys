package search

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// CaptureKind is what made a capture.
type CaptureKind uint8

// The captures.
const (
	CaptureScreenshot CaptureKind = iota
	CaptureRecording
)

// captureKindKeys name each kind in a row's subtitle.
var captureKindKeys = [...]string{CaptureScreenshot: "launcher-capture-screenshot", CaptureRecording: "launcher-capture-recording"}

// CaptureDir is a directory captures are saved in: what saves them
// there, and which of its files they are, by name.
type CaptureDir struct {
	Path  string
	Kind  CaptureKind
	Holds func(name string) bool
}

// CaptureFiles is what is done with a capture beyond opening it: Copy
// puts it on the clipboard, Trash moves it to the trash.
type CaptureFiles interface {
	Copy(ctx context.Context, path string) error
	Trash(ctx context.Context, path string) error
}

// capturesMax is how many captures are listed, the newest.
const capturesMax = 20

// Captures offers the newest screenshots and recordings from two typed
// letters, read from the directories they are saved in, not the whole
// home: each with its thumbnail in the preview pane and Quick Look,
// copied, opened, revealed, sent by mail or moved to the trash.
type Captures struct {
	dirs  []CaptureDir
	files CaptureFiles
	env   Env
	// send attaches a capture to a new message; nil offers no Send by
	// Mail.
	send SendByMail
}

// NewCaptures offers the captures of dirs, handled through files and
// env, sent through send (nil: no Send by Mail).
func NewCaptures(dirs []CaptureDir, files CaptureFiles, env Env, send SendByMail) *Captures {
	return &Captures{dirs: dirs, files: files, env: env, send: send}
}

// Spec implements Provider.
func (*Captures) Spec() Spec { return Spec{Section: SectionCaptures, MinQuery: 2} }

// Whole implements Whole.
func (*Captures) Whole() {}

// capture is a capture row's data.
type capture struct {
	path string
	kind CaptureKind
	at   time.Time
}

// Load implements Loader: the newest captures across the directories,
// newest first. A directory not made yet holds none; one that cannot be
// read is logged and left out.
func (c *Captures) Load(ctx context.Context, publish func([]Entry)) {
	var found []capture
	for _, dir := range c.dirs {
		listing, err := os.ReadDir(dir.Path)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				logRead(ctx, dir.Path, err)
			}
			continue
		}
		for _, d := range listing {
			if !d.Type().IsRegular() || !dir.Holds(d.Name()) {
				continue
			}
			info, err := d.Info()
			if err != nil {
				continue
			}
			found = append(found, capture{path: filepath.Join(dir.Path, d.Name()), kind: dir.Kind, at: info.ModTime()})
		}
	}
	slices.SortFunc(found, func(a, b capture) int { return cmp.Or(b.at.Compare(a.at), cmp.Compare(a.path, b.path)) })
	found = found[:min(len(found), capturesMax)]
	loader := shelllocale.Desktop()
	entries := make([]Entry, len(found))
	for i, f := range found {
		entries[i] = Entry{
			ID: "capture:" + f.path, Title: filepath.Base(f.path),
			Subtitle: shelllocale.T("launcher-capture-subtitle", i18n.Str("kind", shelllocale.T(captureKindKeys[f.kind])), i18n.Str("when", loader.DateTime(f.at))),
			Keywords: "capture recent screenshot recording screen video picture", Icon: launcher.FileThumbnail(f.path),
			Preview: launcher.Preview{Path: f.path}, Data: f,
		}
	}
	publish(entries)
}

// Actions implements Provider: Open, Copy, Reveal in Files, Send by
// Mail, and Delete, which asks first and moves the capture to the trash.
func (c *Captures) Actions(e Entry) []Action {
	f, ok := e.Data.(capture)
	if !ok {
		return nil
	}
	there := func(a Action) Action {
		run := a.Run
		a.Run = func(ctx context.Context) Outcome {
			if gone := pathGone(f.path); gone != nil {
				return gone
			}
			return run(ctx)
		}
		return a
	}
	open := shelllocale.T("launcher-action-open")
	copyTitle := shelllocale.T("launcher-action-copy")
	actions := []Action{
		there(Action{Title: open, Icon: symbolic.Open, Run: func(context.Context) Outcome { return c.env.open(open, f.path) }}),
		there(Action{Title: copyTitle, Icon: symbolic.Copy, Run: func(ctx context.Context) Outcome {
			if err := c.files.Copy(ctx, f.path); err != nil {
				return failed(copyTitle, err)
			}
			return Close{}
		}}),
	}
	actions = append(actions, c.env.revealAction(f.path)...)
	if c.send != nil {
		actions = append(actions, there(c.send([]string{f.path})))
	}
	trash := shelllocale.T("launcher-action-delete-capture")
	del := confirmed(there(Action{Title: trash, Icon: symbolic.Delete, Run: func(ctx context.Context) Outcome {
		if err := c.files.Trash(ctx, f.path); err != nil {
			return failed(trash, err)
		}
		return Close{}
	}}))
	del.Key = ActionKeyDelete
	return append(actions, del)
}

// CaptureDeps is where captures are saved and what handles them.
type CaptureDeps struct {
	Dirs  []CaptureDir
	Files CaptureFiles
}
