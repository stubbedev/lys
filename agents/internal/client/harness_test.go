package client

import (
	"log"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

var now = servicetest.Now

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// sent is what was sent, read once the service has had it.
func sent[T any](hs *harness, what string, of func(*servicetest.Service) []T, count int) []T {
	hs.t.Helper()
	var out []T
	hs.until(what, func() bool {
		hs.service.Mu.Lock()
		defer hs.service.Mu.Unlock()
		out = slices.Clone(of(hs.service))
		return len(out) >= count
	})
	return out
}

// harness is the client in a window over a service.
type harness struct {
	*windowtest.Host
	t       *testing.T
	c       *Client
	service *servicetest.Service
	surface *windowtest.Surface
	logged  *logtest.Log
	// copied is what was put on the clipboard.
	copied []transfer.Content
	// chosen is the folder that is chosen when one is asked for.
	chosen string
	files  []string
}

func (hs *harness) ChooseFolder(_ string, chose func(string)) {
	hs.Needs("ChooseFolder")
	chose(hs.chosen)
}

func (hs *harness) ChooseFiles(_ string, chose func([]string)) {
	hs.Needs("ChooseFiles")
	chose(hs.files)
}

func (hs *harness) Copy(content transfer.Content) error {
	hs.Needs("Copy")
	hs.copied = append(hs.copied, content)
	return nil
}

type setup struct {
	style  func(*config.StylingConfig)
	memory Remembered
	// faces are what text is drawn in, those of treetest for none.
	faces widget.VariantFunc
}

func newHarness(t *testing.T, fill func(*servicetest.Service), s setup) *harness {
	t.Helper()
	conf := config.Defaults()
	conf.Animations.Enabled = false
	if s.style != nil {
		s.style(&conf.Styling)
	}
	if s.faces == nil {
		s.faces = treetest.Variants(t)
	}
	theme := apptheme.New(conf)
	hs := &harness{t: t, logged: &logtest.Log{}, service: servicetest.New()}
	fill(hs.service)
	hs.Host = windowtest.New(t, theme.Sheet, func() { hs.c.Close() })
	memory := remember.In[Remembered](t.TempDir())
	if err := memory.Keep(s.memory); err != nil {
		t.Fatal(err)
	}
	look := widgets.Metrics{Font: s.faces(false, false), Scale: float64(conf.Styling.Scale)}
	hs.Run(func() {
		hs.c = New(Config{
			Metrics: look, Host: hs, Service: hs.service, Sheet: theme.Sheet, KeySym: treetest.KeySym,
			Zone: time.UTC, Pictures: preview.Sources{MIME: browsertest.MIME(t), Pictures: preview.NewPictures(preview.PictureBudget)}, Home: "/home/user", Now: func() time.Time { return now }, Environ: func() []string { return nil }, Log: log.New(hs.logged, "", 0), Memory: memory,
		})
	})
	hs.surface = hs.Surface(hs.c.Root())
	hs.Open()
	hs.Use()
	hs.Run(hs.c.Start)
	hs.until("the projects are read", func() bool { return hs.c.read || hs.c.lost != nil })
	return hs
}

// until waits for what the service tells beside the loop to have come.
func (hs *harness) until(what string, done func() bool) {
	hs.t.Helper()
	waittest.Until(hs.t, func() (ok bool) {
		hs.Run(func() { ok = done() })
		return ok
	}, what)
}

// lay lays the window out at a size.
func (hs *harness) lay(w, h int) {
	hs.Run(func() { widget.ArrangeOwn(hs.c.Root(), render.Rect{W: w, H: h}) })
}

// key presses sym with the keyboard where the client put it.
func (hs *harness) key(sym xkb.Keysym, mods app.Mods) {
	hs.t.Helper()
	hs.Key(hs.c.Root(), hs.Focused, hs.c.OnKey(), sym, mods)
}

// side is the sidebar in words: a project with its rows, each with what it says
// at its end when that is no time.
func (hs *harness) side() string {
	var out []string
	hs.Run(func() {
		last := agentsapi.WorkspaceID("")
		for _, r := range hs.c.side.Rows() {
			if r.Key.project != last {
				last = r.Key.project
				if r.Heading != "" {
					out = append(out, r.Heading+":")
				}
			}
			row := r.Title
			if r.Why != "" {
				row += " (" + r.Why + ")"
			}
			if hs.c.open() != "" && r.Key.session == hs.c.open() {
				row = "*" + row
			}
			out = append(out, row)
		}
	})
	return strings.Join(out, " | ")
}

func (hs *harness) lists(want string) {
	hs.t.Helper()
	waittest.UntilShowing(hs.t, func() bool { return hs.side() == want }, "the sidebar with "+want, hs.side)
}

func home(name string) string { return filepath.Join("/home/user", name) }

// cardOpened is the card that opened last, in the popover it is shown in.
func (hs *harness) cardOpened() *widget.Box {
	hs.t.Helper()
	content := hs.Asked().Content
	var over *widget.Box
	hs.Run(func() {
		over = widget.NewBox(widget.Column, 0, 0).Append(content, false)
		over.AddClass("agents-offers")
		if _, err := hs.Popover(app.PopoverConfig{Content: over}); err != nil {
			hs.t.Error(err)
		}
	})
	return over
}

// press clicks the button under root that is called label.
func (hs *harness) press(root widget.Widget, label string) {
	hs.t.Helper()
	hs.Do(func() {
		b := find(root, func(b *widget.Button) bool {
			return widget.IsVisible(b) && widget.IsEnabled(b) && strings.HasPrefix(shownWords(b), label)
		})
		if b == nil {
			hs.t.Fatalf("there is no button %q in %q", label, shownWords(root))
		}
		(*b).ClickAt(widget.Point{})
	})
}

// called is the name that assistive technology has for w.
func (hs *harness) called(w widget.Widget) (name string) {
	hs.Run(func() { name = i18n.Unisolated(widget.Describe(w).Name) })
	return name
}

// reads are the words on show under root.
func (hs *harness) reads(root widget.Widget) (out string) {
	hs.Run(func() { out = shownWords(root) })
	return out
}

func shownWords(root widget.Widget) string {
	var out []string
	visit(root, func(w widget.Widget) {
		switch w := w.(type) {
		case *widget.Label:
			out = append(out, w.Text())
		case *widget.TextArea:
			out = append(out, w.Text())
		}
	})
	return i18n.Unisolated(strings.Join(out, " "))
}

func visit(w widget.Widget, do func(widget.Widget)) {
	if !widget.IsVisible(w) {
		return
	}
	do(w)
	if p, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, k := range p.Children() {
			visit(k, do)
		}
	}
}

func find[T widget.Widget](root widget.Widget, is func(T) bool) *T {
	var out *T
	visit(root, func(w widget.Widget) {
		if one, ok := w.(T); ok && out == nil && is(one) {
			out = &one
		}
	})
	return out
}
