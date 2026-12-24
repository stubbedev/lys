package launcher

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/mail/mailapi"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// lookedAtHistory is a text file to look at, and a clipboard history
// holding it as a copied file and a copied picture 4 by 3 pixels.
func lookedAtHistory(t *testing.T, own func(func())) (string, *launcherClipboard) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("first line\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	return path, newLauncherClipboard(t, own, [2]string{mediatype.PNG, pic.String()}, [2]string{mediatype.URIList, uri + "\r\n"})
}

// quickLookPanel is a search panel over that history, and the file.
func quickLookPanel(t *testing.T) (*panelHarness, *panel, string) {
	t.Helper()
	h, path := quickLookHarness(t)
	p, _ := h.openPanel()
	return h, p, path
}

// quickLookHarness is the harness of a search panel over that history,
// the panel not open yet, and the file.
func quickLookHarness(t *testing.T) (*panelHarness, string) {
	t.Helper()
	h := newPanelHarness(t)
	path, clip := lookedAtHistory(t, h.own)
	h.cfg.Launcher.Search.Providers = append(h.cfg.Launcher.Search.Providers, config.SearchClipboard)
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Clipboard = clip
		return d
	}
	return h, path
}

func (p *panel) selectedRow() search.Row {
	row, _ := p.selected()
	return row
}

func isPicture(r search.Row) bool { return r.Entry != nil && r.Entry.Preview.Load != nil }

func isFile(path string) func(search.Row) bool {
	return func(r search.Row) bool { return r.Entry != nil && r.Entry.Preview.Path == path }
}

// lookShowsFile waits for Quick Look to show path's text.
func lookShowsFile(h *harness, q *quickLook, path string) {
	h.t.Helper()
	h.until("Quick Look showing "+path, func() bool {
		v := q.look.View()
		return q.shows == quickLookFile && v.Path() == path && v.Renderer() == preview.Text && h.look() != nil
	})
}

// lookShowsPicture waits for Quick Look to show the 4 by 3 picture in
// the shared preview's zoomable view, at its size, over a detail line
// giving its kind and size.
func lookShowsPicture(h *harness, q *quickLook) {
	h.t.Helper()
	h.until("Quick Look showing the picture", func() bool {
		v := q.look.View()
		views := treetest.All[*widget.ImageView](v.Root())
		return q.shows == quickLookPicture && h.look() != nil && v.Renderer() == preview.Image && v.Path() == "" &&
			len(views) == 1 && views[0].Measure(widget.Row, widget.Unknown).Nat == 4 && views[0].Measure(widget.Column, 4).Nat == 3 &&
			h.look().title == "" && v.Name() == ""
	})
}

// Shift+Space opens Quick Look on the selected file over the panel,
// larger than the side pane; a second press closes it, and so does
// Escape, which leaves the panel open. A plain Space in a field with
// text in it is the field's.
func TestQuickLookOpensAndClosesByItsKey(t *testing.T) {
	h, p, path := quickLookPanel(t)
	q := p.v.ql
	h.typed(p, "notes.txt")
	h.until("the copied file selected", func() bool { return isFile(path)(p.selectedRow()) })

	if h.key("space") {
		t.Error("a plain Space in a field with text in it must type")
	}
	if q.shown() {
		t.Fatal("a plain Space in a field with text in it opened Quick Look")
	}

	if !h.key("Shift+space") {
		t.Fatal("Shift+Space was not taken")
	}
	lookShowsFile(h.harness, q, path)
	w := h.look()
	if w.cfg.AppID != wmipc.QuickLookAppID || int(w.cfg.Width) <= p.v.pane.width || len(h.looks) != 1 {
		t.Errorf("Quick Look opened %d windows, the last %+v, want its own wider than the %d-wide pane", len(h.looks), w.cfg, p.v.pane.width)
	}
	if slices.Contains(treetest.All[widget.Widget](p.v.root), widget.Widget(q.look.View().Root())) {
		t.Error("Quick Look shows inside the launcher's surface")
	}
	if !h.key("Shift+space") {
		t.Fatal("a second Shift+Space was not taken")
	}
	if q.shown() || q.look.View().Renderer() != preview.Empty || !w.closed {
		t.Fatalf("a second press left Quick Look showing %v, its window closed %v", q.look.View().Renderer(), w.closed)
	}

	h.key("Shift+space")
	lookShowsFile(h.harness, q, path)
	if !h.key("Escape") {
		t.Fatal("Escape was not taken")
	}
	if q.shown() {
		t.Error("Escape left Quick Look open")
	}
	h.loop.pump()
	if h.s.panel != p || p.closing {
		t.Error("closing Quick Look closed the panel")
	}
}

// In the clipboard history, whose field starts empty, a plain Space
// opens Quick Look: a copied picture shows at its size, the arrows step
// the history underneath to the copied file, and Space closes it.
func TestSpaceOnAnEmptyFieldLooksAtTheClipboardHistory(t *testing.T) {
	h, p, path := quickLookPanel(t)
	q := p.v.ql
	h.typed(p, "cliphist")
	h.until("the clipboard history's row", func() bool { return p.selectedTitle() == shelllocale.T("launcher-picker-clipboard") })
	h.key("Return")
	h.until("the history", func() bool { return p.depth == 1 && len(p.rowTitles()) == 2 && p.v.Entry.Text() == "" })
	for !isPicture(p.selectedRow()) {
		h.key("Down")
	}

	if !h.key("space") {
		t.Fatal("Space on an empty field was not taken")
	}
	lookShowsPicture(h.harness, q)
	if !h.key("Down") {
		t.Fatal("Down was not Quick Look's")
	}
	lookShowsFile(h.harness, q, path)
	if !isFile(path)(p.selectedRow()) {
		t.Error("Down left the history's selection where it was")
	}
	if !h.key("Up") {
		t.Fatal("Up was not Quick Look's")
	}
	lookShowsPicture(h.harness, q)
	if !h.key("space") || q.shown() {
		t.Error("Space did not close Quick Look")
	}
	if p.depth != 1 {
		t.Error("closing Quick Look left the history")
	}
}

// [launcher.keybindings] quick-look rebinds the key: the new one opens
// and closes Quick Look, the default no longer does.
func TestTheQuickLookKeyIsConfigurable(t *testing.T) {
	h := newPanelHarness(t)
	path, clip := lookedAtHistory(t, h.own)
	h.cfg.Launcher.Keybindings = map[string]string{"quick-look": "F3"}
	h.cfg.Launcher.Search.Providers = append(h.cfg.Launcher.Search.Providers, config.SearchClipboard)
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Clipboard = clip
		return d
	}
	p, _ := h.openPanel()
	h.typed(p, "notes.txt")
	h.until("the copied file selected", func() bool { return isFile(path)(p.selectedRow()) })
	if h.key("Shift+space") || p.v.ql.shown() {
		t.Error("Shift+Space opened Quick Look though quick-look is F3")
	}
	if !h.key("F3") {
		t.Fatal("F3 was not taken")
	}
	lookShowsFile(h.harness, p.v.ql, path)
	if !h.key("F3") || p.v.ql.shown() {
		t.Error("a second F3 did not close Quick Look")
	}
}

// Quick Look's Open opens the file shown through the opener the shell
// gives the launcher and closes the launcher, so the app it opens in
// takes the keyboard; without an opener it offers no Open.
func TestQuickLookOpensTheFileThroughTheOpener(t *testing.T) {
	for _, opener := range []bool{true, false} {
		h := newPanelHarness(t)
		var opened []string
		if opener {
			h.s.d.OpenFile = func(path string) { opened = append(opened, path) }
		}
		path, clip := lookedAtHistory(t, h.own)
		h.cfg.Launcher.Search.Providers = append(h.cfg.Launcher.Search.Providers, config.SearchClipboard)
		deps := h.s.d.Search
		h.s.d.Search = func() search.Deps {
			d := deps()
			d.Clipboard = clip
			return d
		}
		p, _ := h.openPanel()
		h.typed(p, "notes.txt")
		h.until("the copied file selected", func() bool { return isFile(path)(p.selectedRow()) })
		h.key("Shift+space")
		lookShowsFile(h.harness, p.v.ql, path)
		buttons := shownButtons(p.v.ql.look.View().Root())
		if !opener {
			if len(buttons) != 0 {
				t.Errorf("without an opener Quick Look offers %d buttons", len(buttons))
			}
			continue
		}
		if len(buttons) != 1 || !buttons[0].Visible() {
			t.Fatalf("Quick Look offers %d buttons, want Open", len(buttons))
		}
		buttons[0].OnClick()
		if !slices.Equal(opened, []string{path}) {
			t.Errorf("Open opened %q, want %q", opened, path)
		}
		h.until("the panel to close", func() bool { return h.s.panel == nil })
	}
}

// In a rofi mode Space is select-element, never Quick Look: Shift+Space
// opens it on the selected file even before the selection rests,
// Escape closes it and leaves the session open.
func TestARofiModeLooksByShiftSpaceAlone(t *testing.T) {
	h := newHarness(t)
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("first line\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.s.d.Vault = func() engine.Mode { return &filedMode{path: path} }
	h.open(launcheripc.SessionOptions{Modes: []string{config.LauncherModeVault}}, false)
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 2 })
	a := h.s.cur
	q := a.views.ql
	if h.key("space") || q.shown() {
		t.Error("a plain Space in a rofi mode opened Quick Look")
	}
	if !h.key("Shift+space") {
		t.Fatal("Shift+Space was not taken")
	}
	lookShowsFile(h, q, path)
	if !h.key("Escape") || q.shown() {
		t.Fatal("Escape did not close Quick Look")
	}
	h.loop.pump()
	if h.s.cur != a {
		t.Error("Escape closing Quick Look ended the session")
	}
	h.key("Shift+space")
	lookShowsFile(h, q, path)
	h.key("Down")
	h.until("Quick Look to close on a row it does not show", func() bool { return !q.shown() && !a.lookWanted })
	if h.s.model.textAt(h.s.sel) != "facts" {
		t.Errorf("Down moved to %q, want the facts row", h.s.model.textAt(h.s.sel))
	}
}

// The rofi clipboard mode looks at a copied picture.
func TestTheClipboardModeLooksAtACopiedPicture(t *testing.T) {
	h := newHarness(t)
	_, clip := lookedAtHistory(t, h.own)
	h.s.d.Clipboard = clip
	mode := "clipboard"
	h.open(launcheripc.SessionOptions{Mode: &mode}, false)
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 2 })
	h.key("Down")
	h.key("Shift+space")
	q := h.s.cur.views.ql
	lookShowsPicture(h, q)
	if !h.key("Shift+space") || q.shown() {
		t.Error("a second Shift+Space did not close Quick Look")
	}
}

func TestQuickLookKeys(t *testing.T) {
	accel := func(spec string) app.Accel {
		a, err := app.ParseAccel(spec)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	toggles := []app.Accel{accel("F3")}
	for spec, want := range map[string]string{
		"F3": "close", "space": "close", "Escape": "close",
		"Up": "step -1", "Left": "step -1", "Down": "step 1", "Right": "step 1",
		"Return": "pass", "a": "pass", "Control+space": "pass", "Shift+Down": "pass",
	} {
		did := "pass"
		captured := quickLookCaptured(accel(spec), toggles, func() { did = "close" }, func(step int) { did = fmt.Sprintf("step %d", step) })
		if did != want || captured != (want != "pass") {
			t.Errorf("%s does %s (captured %v), want %s", spec, did, captured, want)
		}
	}
	if accel("space") != spaceAccel {
		t.Error("spaceAccel is not a plain Space")
	}
}

// In a rofi mode too, Open opens the file and ends the session.
func TestARofiModesQuickLookOpensTheFile(t *testing.T) {
	h := newHarness(t)
	var opened []string
	h.s.d.OpenFile = func(path string) { opened = append(opened, path) }
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.s.d.Vault = func() engine.Mode { return &filedMode{path: path} }
	_, reply := h.open(launcheripc.SessionOptions{Modes: []string{config.LauncherModeVault}}, false)
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 2 })
	q := h.s.cur.views.ql
	h.key("Shift+space")
	lookShowsFile(h, q, path)
	buttons := shownButtons(q.look.View().Root())
	if len(buttons) != 1 {
		t.Fatalf("Quick Look offers %d buttons, want Open", len(buttons))
	}
	buttons[0].OnClick()
	if !slices.Equal(opened, []string{path}) {
		t.Errorf("Open opened %q, want %q", opened, path)
	}
	if f := h.frame(reply); f.Type != launcheripc.FrameCancelled {
		t.Errorf("the session answered %+v, want cancelled", f)
	}
	if q.shown() {
		t.Error("the ended session's Quick Look still shows")
	}
}

// A copied picture that does not decode keeps Quick Look open, saying
// why as the shared preview says it of a file.
func TestQuickLookSaysWhyACopiedPictureCannotShow(t *testing.T) {
	h := newHarness(t)
	h.s.d.Clipboard = newLauncherClipboard(t, h.own, [2]string{mediatype.PNG, "not a picture"})
	mode := "clipboard"
	h.open(launcheripc.SessionOptions{Mode: &mode}, false)
	h.until("the row", func() bool { return h.s.cur != nil && h.s.model.len() == 1 })
	h.key("Shift+space")
	q := h.s.cur.views.ql
	h.until("Quick Look saying why", func() bool { return q.shown() && q.look.View().Renderer() == preview.Failed })
	if h.look() == nil || len(treetest.All[*widget.ImageView](q.look.View().Root())) != 0 {
		t.Errorf("the undecodable picture leaves the window open %v, showing %d image views", h.look() != nil, len(treetest.All[*widget.ImageView](q.look.View().Root())))
	}
}

// footerSays reports the footer naming key for Quick Look.
func footerSays(p *panel, key string) bool {
	return strings.Contains(p.v.Hints.Markup(), "<b>"+key+"</b> "+shelllocale.T("launcher-footer-quick-look"))
}

// The footer names the configured Quick Look key on a row Quick Look
// shows, a copied file or picture, and says nothing of it on a row it
// does not, a quicklink.
func TestTheFooterNamesTheQuickLookKeyOnARowItShows(t *testing.T) {
	for _, keys := range []string{"", "F3"} {
		h := newPanelHarness(t)
		path, clip := lookedAtHistory(t, h.own)
		want := "Shift+space"
		if keys != "" {
			h.cfg.Launcher.Keybindings = map[string]string{"quick-look": keys}
			want = keys
		}
		h.cfg.Launcher.Search.Providers = append(h.cfg.Launcher.Search.Providers, config.SearchClipboard)
		deps := h.s.d.Search
		h.s.d.Search = func() search.Deps {
			d := deps()
			d.Clipboard = clip
			return d
		}
		p, _ := h.openPanel()
		h.typed(p, "notes.txt")
		h.until("the copied file selected", func() bool { return isFile(path)(p.selectedRow()) })
		h.until("the footer naming "+want, func() bool { return footerSays(p, want) })

		h.typed(p, "Alpha Docs")
		h.until("the quicklink selected", func() bool { return p.selectedTitle() == "Alpha Docs" })
		h.loop.pump()
		if strings.Contains(p.v.Hints.Markup(), shelllocale.T("launcher-footer-quick-look")) {
			t.Errorf("a quicklink's footer offers Quick Look: %q", p.v.Hints.Markup())
		}
		if !strings.Contains(p.v.Hints.Markup(), "Esc") {
			t.Errorf("the quicklink's footer was not written: %q", p.v.Hints.Markup())
		}
	}
}

// Quick Look's window fits the output the launcher shows on: the one
// launcher.monitor names, else the compositor's focused one, never just
// the first; with no output known it opens at its least size.
func TestQuickLookFitsTheOutputTheLauncherShowsOn(t *testing.T) {
	for _, tc := range []struct {
		name    string
		monitor string
		focused string
		want    image.Point
	}{
		{"focused", "", "HDMI-A-1", image.Pt(2560, 1440)},
		{"monitor", "DP-1", "HDMI-A-1", image.Pt(1280, 800)},
		{"none", "", "", image.Point{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, p, path := quickLookPanel(t)
			if tc.want != (image.Point{}) {
				outs := []*app.Output{{Name: "DP-1", LogicalW: 1280, LogicalH: 800}, {Name: "HDMI-A-1", LogicalW: 2560, LogicalH: 1440}}
				h.s.d.Outputs = func() []*app.Output { return outs }
				h.s.d.FocusedOutput = func() (string, bool) { return tc.focused, true }
				h.cfg.Launcher.Monitor = tc.monitor
			}
			h.typed(p, "notes.txt")
			h.until("the copied file selected", func() bool { return isFile(path)(p.selectedRow()) })
			h.key("Shift+space")
			lookShowsFile(h.harness, p.v.ql, path)
			got := image.Pt(int(h.look().cfg.Width), int(h.look().cfg.Height))
			box := image.Pt(tc.want.X*7/10, tc.want.Y*7/10)
			if tc.want == (image.Point{}) {
				box = image.Pt(quicklook.MinW, quicklook.MinH)
			}
			if got.X > max(box.X, quicklook.MinW)+64 || got.Y > max(box.Y, quicklook.MinH)+64 || got.Y < box.Y {
				t.Errorf("on %v Quick Look opened %v, want text fitted into %v", tc.want, got, box)
			}
		})
	}
}

// The compositor closing Quick Look's window hands the keys back to the
// panel: Shift+Space opens it again rather than closing nothing.
func TestTheCompositorClosingQuickLookHandsTheKeysBack(t *testing.T) {
	h, p, path := quickLookPanel(t)
	h.typed(p, "notes.txt")
	h.until("the copied file selected", func() bool { return isFile(path)(p.selectedRow()) })
	h.key("Shift+space")
	lookShowsFile(h.harness, p.v.ql, path)
	h.look().cfg.OnClosed()
	if p.v.ql.shown() {
		t.Fatal("Quick Look still counts as shown after the compositor closed its window")
	}
	if !h.key("Shift+space") {
		t.Fatal("Shift+Space was not taken")
	}
	lookShowsFile(h.harness, p.v.ql, path)
	if len(h.looks) != 2 {
		t.Errorf("Shift+Space after the compositor closed Quick Look opened %d windows in all, want 2", len(h.looks))
	}
}

// In a rofi mode, the compositor closing Quick Look's window ends the
// wish for it: moving the selection does not open it again.
func TestARofiModesQuickLookClosedByTheCompositorStaysClosed(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(path, []byte("first line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.s.d.Vault = func() engine.Mode { return &filedMode{path: path} }
	h.open(launcheripc.SessionOptions{Modes: []string{config.LauncherModeVault}}, false)
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 2 })
	a := h.s.cur
	h.key("Shift+space")
	lookShowsFile(h, a.views.ql, path)
	h.look().cfg.OnClosed()
	if a.lookWanted || a.views.ql.shown() {
		t.Fatalf("after the compositor closed Quick Look: wanted %v, shown %v", a.lookWanted, a.views.ql.shown())
	}
	h.key("Down")
	h.key("Up")
	h.loop.pump()
	if len(h.looks) != 1 {
		t.Errorf("moving the selection after the compositor closed Quick Look opened %d windows in all, want the one", len(h.looks))
	}
}

// lookBox is lys-mail and its client as the launcher's Quick Look
// test reaches them: every message shows as a text file.
type lookBox struct{ dir string }

func (lookBox) Reachable() bool { return true }

func (b lookBox) Show(_ context.Context, id int64, subject string, _ mail.Pictures) (mail.Shown, error) {
	path := filepath.Join(b.dir, fmt.Sprintf("%d.txt", id))
	return mail.Shown{Path: path}, os.WriteFile(path, []byte(subject+"\n"), 0o600)
}

func (lookBox) Attachment(context.Context, int64, mailapi.Attachment) (string, error) {
	return "", errors.New("no attachments")
}

func (lookBox) Discard(path string) error { return os.Remove(path) }

func (lookBox) Answer(context.Context, mailapi.Answer, int64, string) error { return nil }

func (lookBox) Open(context.Context, int64, string) error { return nil }

func (lookBox) SetRead(context.Context, []int64, bool) error { return nil }

func (lookBox) MoveTo(context.Context, []int64, mailapi.Role) ([]mailapi.Moved, error) {
	return nil, nil
}

func (lookBox) Restore(context.Context, []mailapi.Moved) error { return nil }

func (lookBox) Compose(context.Context, mail.NewMessage, string) error { return nil }

func (lookBox) ByMessageID(_ context.Context, messageID string) (int64, error) {
	return 0, fmt.Errorf("<%s>: %w", messageID, mail.ErrMessageGone)
}

// A mail row shows its message in Quick Look when the launcher's Quick
// Look shows lys-mail's messages, and closes it when it does not.
func TestAMailRowShowsItsMessageInQuickLookOnlyWithMail(t *testing.T) {
	h := newHarness(t)
	d := quicklook.Deps{Windows: h.s.d.QuickLook, Invoke: h.loop.invoke, Spawn: func(fn func()) { go fn() }, Font: h.s.d.Font, MIME: h.s.d.MIME, Scale: func() float64 { return 1 }}
	row := engine.Preview{Message: &engine.PreviewMessage{ID: 7, Subject: "Compilers"}}
	without := newQuickLook(d)
	if without.show(context.Background(), "mail:7", row, preview.Sources{MIME: h.s.d.MIME}) {
		t.Fatal("a Quick Look without mail shows a message")
	}
	d.Mail = quicklook.MailDeps{Box: lookBox{dir: t.TempDir()}}
	with := newQuickLook(d)
	if !with.show(context.Background(), "mail:7", row, preview.Sources{MIME: h.s.d.MIME}) {
		t.Fatal("a Quick Look with mail does not show the message")
	}
	h.until("the message shown", func() bool { return filepath.Base(with.look.View().Path()) == "7.txt" })
	with.close()
}

// shownButtons are the buttons Quick Look offers: those of its view that
// show, without the index sheet's toggle a single item hides.
func shownButtons(root widget.Widget) []*widget.Button {
	return slices.DeleteFunc(treetest.All[*widget.Button](root), func(b *widget.Button) bool { return !b.Visible() })
}
