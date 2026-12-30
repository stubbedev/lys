package launcher

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// dumpDebounce is how long -dump waits for the matches to settle.
const dumpDebounce = 150 * time.Millisecond

// typeSettle is what the compositor gets to hand the keyboard back to
// the window under a closed surface: closing and typing go over separate
// connections, so nothing orders them.
const typeSettle = 40 * time.Millisecond

// Window is the launcher's layer surface (*app.LayerWindow).
type Window interface {
	Close()
	SetFocus(w widget.Widget) error
	// SetOpacity fades the surface in the compositor, with the blur behind
	// it; an error is a compositor without the protocol.
	SetOpacity(alpha float64) error
	// Scale is the device scale the surface presents at; OnScaleChanged
	// hears each change.
	Scale() render.DeviceScale
	OnScaleChanged(fn func(render.DeviceScale)) (cancel func())
}

// Deps are what the shell hands the surface.
type Deps struct {
	// Home is the user's home directory: what ~ stands for, and where
	// the file modes and the file search start.
	Home string
	// Windows is the compositor's window IPC the window modes switch
	// through (modes.WindowsOn); nil when there is none.
	Windows modes.WindowBackend
	// Now is the clock launches are stamped and rows' recency read by.
	Now func() time.Time
	// Getenv reads the environment the modes find the terminal in.
	Getenv func(string) string
	// Invoke runs fn on the UI loop (app.Invoke).
	Invoke func(fn func())
	// FileIcons shows the rows' icon files.
	FileIcons *widgets.FileIcons
	// After runs fn on the UI loop after d; the returned stop cancels.
	After func(d time.Duration, fn func()) (stop func())
	// Config is the live config.
	Config func() *config.Config
	// Open maps the layer surface for one session.
	Open func(cfg app.LayerConfig) (Window, error)
	// Font paints every label; Variants gives the message line and
	// markup rows their bold and italic faces.
	Font     render.Font
	Variants widget.VariantFunc
	// Sheet is the shell's stylesheet (the .launcher-* rules), and
	// SheetPriority its priority, which a session's -font/-style CSS
	// sits above.
	Sheet         *widget.Stylesheet
	SheetPriority int
	// Outputs lists the connected outputs, for launcher.monitor.
	Outputs func() []*app.Output
	// MonitorWidth is the width a percent -width resolves against (the
	// compositor picks the output, so the first one stands in).
	MonitorWidth func() int
	// Clipboard is the history the clipboard mode reads (nil: none).
	Clipboard modes.ClipboardHistory
	// Vault builds the vault mode for a session (nil: no vault mode).
	Vault func() engine.Mode
	// Copy puts a pick on the clipboard, on the UI loop.
	Copy func(text string) error
	// Type enters text in the focused window (typetext.Type).
	Type func(text string, caretBack int) error
	// Paste pastes the clipboard into the focused window
	// (typetext.Paste).
	Paste func() error
	// OpenHistory opens the launch history (a test seam).
	OpenHistory func() (*engine.History, error)
	// Search is what the search panel's providers draw on.
	Search func() search.Deps
	// OpenFrecency opens what the search panel has learned.
	OpenFrecency func() (*search.Frecency, error)
	// Watch calls fn on the UI loop when the files a kept source reads
	// change (the application); the search panel's kept sources load
	// again then. Nil loads them again in every session.
	Watch search.Watcher
	// Wallpapers is what the wallpaper picker sets wallpapers through; nil
	// leaves the shell without the picker.
	Wallpapers Wallpapers
	// FocusedOutput is the compositor's focused output, false when it
	// cannot tell.
	FocusedOutput func() (string, bool)
	// Emoji is the emoji table the grid and the emoji mode show
	// (emoji.Table).
	Emoji func() []emoji.Emoji
	// FireHook runs a -on-* hook (engine.FireHook through the shell's
	// spawner); New refuses a nil one.
	FireHook func(command string, ctx engine.HookContext)
	// Spawner starts what the launcher runs: the modes' commands and
	// apps, and the hooks.
	Spawner *spawn.Spawner
	// Apps is the index the modes find default and installed apps in.
	Apps *opener.Index
	// MIME is the mimetype database previews and thumbnails type files by.
	MIME *mime.Database
	// QuickLook is where Quick Look opens its window
	// (quicklook.Of), fitted to the output the session shows on;
	// quicklook.None offers no Quick Look, and New refuses a nil one.
	QuickLook *quicklook.Windows
	// OpenFile opens a file in its default app (app.OpenPath), from Quick
	// Look's Open button; nil shows no button.
	OpenFile func(path string)
	// Fonts lay out the message files previews and Quick Look show; nil
	// shows them as other documents.
	Fonts *htmlview.Fonts
	// People is what the cards of the people the search finds draw on, read
	// as the panel is built; nil, or nil from it, shows none.
	People func() *People
	// QuickLookMail is what Quick Look shows a mail row's message and
	// acts on it through; the zero MailDeps shows none.
	QuickLookMail quicklook.MailDeps
	// OpenFileIndex opens the index combi's files search
	// (fileindex.Open); New refuses a nil one.
	OpenFileIndex func(fileindex.Config) (*fileindex.Index, error)
	// FilesTouched hears the file index's updates while the content
	// sources read files by their text (fileindex.Config.Touched); nil
	// hears none.
	FilesTouched func(fileindex.Touched)
	// ShowItem shows a file in the file manager (engine.ShowItem); New
	// refuses a nil one.
	ShowItem func(ctx context.Context, path string) error
	// Documents opens a font for its preview's specimen in the document
	// helper (dochelper.Opener); nil shows a font's icon.
	Documents func(doc dochelper.Opening) *dochelper.Client
	// ReadText reads the text in a picture Quick Look shows, for it to
	// be selected, copied and found; nil reads none.
	ReadText func(ctx context.Context, path string) (dochelper.ImageText, error)
}

// pendingSelection is where the next match list puts the selection.
type pendingSelection struct {
	keep bool
	at   *int
}

// active is one live session (ActiveSession).
type active struct {
	sess *launcheripc.Session
	// act is the session's engine, started before its views; nil only
	// for a -e dialog, which has no list to drive.
	act        *actor
	ui         uiSettings
	history    *engine.History
	modePrompt string
	modeName   string
	// masked is the mode asking for a secret: the input shows as dots
	// and hooks are not told it.
	masked bool
	// decided: the user accepted or cancelled, so tearing the list down
	// fires no -on-selection-changed.
	decided bool
	// dialog is -e: message only, any bound key closes with code 0.
	dialog bool
	dump   bool
	// dumpStop cancels the pending -dump reply.
	dumpStop func()
	pending  pendingSelection
	win      Window
	views    *views
	thumbs   engine.Thumbnailer
	ctx      context.Context
	cancel   context.CancelFunc
	keys     []keyBinding
	mouse    []mouseEntry
	// afterClose runs once the surface has gone and the keyboard with it.
	afterClose func()
	// stateGen counts the states loaded, which a row's preview and menu
	// were asked for.
	stateGen uint64
	// previews is the active mode describing its rows; preview loads the
	// selected one once it rests, and previewing is the row asked for,
	// nil for none.
	previews   bool
	preview    *previewLoader
	previewing *rowPreviewRequest
	// menuAsked is the row whose context menu the mode was asked for,
	// nil for none.
	menuAsked *rowMenuRequest
	// landed is the last preview the mode gave for the row asked for;
	// quickLook are the keys that open and close Quick Look, and
	// lookWanted is Quick Look asked for, showing or waiting for its row.
	landed     enginePreview
	quickLook  []app.Accel
	lookWanted bool
}

// rowMenuRequest is a row's context menu asked of the mode: the row,
// and the pixel it opens at.
type rowMenuRequest struct {
	key rowKey
	at  widget.Point
}

// rowPreviewRequest is the row the pane is loading or showing, the
// context its load runs under, and whether the mode was asked for it.
type rowPreviewRequest struct {
	key   rowKey
	ctx   context.Context
	asked bool
}

// Surface is the launcher: it serves the
// launcher socket's sessions on the UI loop.
type Surface struct {
	d   Deps
	cur *active
	// panel is the live search session, picker the live wallpaper picker
	// and emojiGrid the live emoji grid; at most one of cur, panel, picker
	// and emojiGrid lives.
	panel     *panel
	picker    *picker
	emojiGrid *emojiGrid
	// views are the search panel's, kept between panels.
	views *panelViews
	// sources are the search panel's, kept for the surface's lifetime.
	sources      *search.Sources
	openFrecency func() (*search.Frecency, error)
	model        matchModel
	multi        multiSelect
	sel          int
	// work counts what the surface runs off the loop, each on its own
	// goroutine: the engines, the loads of icons, thumbnails and
	// previews, the typing of a pick and the closing of a history. All
	// of it ends once the sessions that started it have.
	work sync.WaitGroup
	// spawn runs the picker's thumbnail work, in work.
	spawn func(func())
	// thumbs makes the rows' and previews' thumbnails for every session,
	// and pictures holds the pictures the previews decode.
	thumbs   *thumbnail.Thumbnailer
	pictures *preview.Pictures
	// lookWindows are where the sessions' Quick Look opens.
	lookWindows *quicklook.Windows
	// files is the index the files mode searches, kept between sessions.
	files fileIndex
}

// New builds the surface over its collaborators.
func New(d Deps) *Surface {
	if err := d.check(); err != nil {
		panic(err)
	}
	s := &Surface{d: d, sel: -1, sources: search.NewSources(d.Watch, d.Now), thumbs: thumbnail.New(thumbnail.Defaults(xdg.OS, d.MIME)), pictures: preview.NewPictures(preview.PictureBudget)}
	s.spawn = s.work.Go
	s.lookWindows = d.QuickLook.On(s.lookOutput)
	s.files.open, s.files.home, s.files.getenv, s.files.touched = d.OpenFileIndex, d.Home, d.Getenv, d.FilesTouched
	s.openFrecency = s.sources.Frecency(func() (*search.Frecency, error) { return s.d.OpenFrecency() })
	return s
}

// errMissingDep is a collaborator New cannot run without.
var errMissingDep = errors.New("launcher: a required Deps field is nil")

// check refuses Deps that lack a collaborator the surface reaches the
// system through.
func (d Deps) check() error {
	if err := d.QuickLook.Check(); err != nil {
		return fmt.Errorf("launcher: Deps.QuickLook: %w", err)
	}
	for _, f := range []struct {
		name    string
		missing bool
	}{
		{"FireHook", d.FireHook == nil},
		{"OpenFileIndex", d.OpenFileIndex == nil},
		{"ShowItem", d.ShowItem == nil},
	} {
		if f.missing {
			return fmt.Errorf("%w: %s", errMissingDep, f.name)
		}
	}
	return nil
}

// previewSources are what a session's file previews load through: the
// surface's thumbnailer and pictures, and the helper a font's specimen
// is laid out in.
func (s *Surface) previewSources() preview.Sources {
	return preview.Sources{MIME: s.d.MIME, Thumbnails: s.thumbs, Fonts: s.d.Fonts, Pictures: s.pictures, Documents: s.d.Documents}
}

// Open implements launcheripc.Handler: the session moves onto the loop.
func (s *Surface) Open(sess *launcheripc.Session) {
	s.d.Invoke(func() { s.openSession(sess) })
}

// ClientGone implements launcheripc.Handler: a CLI that went away ends
// its session if it is still the live one, and its connection is
// released either way.
func (s *Surface) ClientGone(id uint64) {
	s.d.Invoke(func() {
		if s.cur != nil && s.cur.sess.ID == id {
			s.releaseCurrent()
		}
		for _, v := range s.liveViews() {
			if v.session().ID == id {
				v.release()
			}
		}
	})
}

// view is a session surface of its own beside the classic list: the
// search panel, the wallpaper picker and the emoji grid.
type view interface {
	session() *launcheripc.Session
	// wants reports whether a session asking for o asks for this view,
	// which the bind that opened it closes.
	wants(o launcheripc.SessionOptions) bool
	// dismiss ends the session cancelled.
	dismiss()
	// release ends the session for a client that went away.
	release()
}

// liveViews are the live views, the picker, the emoji grid and the panel in
// that order.
func (s *Surface) liveViews() []view {
	out := make([]view, 0, 3)
	if s.picker != nil {
		out = append(out, s.picker)
	}
	if s.emojiGrid != nil {
		out = append(out, s.emojiGrid)
	}
	if s.panel != nil {
		out = append(out, s.panel)
	}
	return out
}

// chosenFrame is the result frame of a view that picked text.
func chosenFrame(text string) launcheripc.ServerFrame {
	return launcheripc.Result(0, []launcheripc.Selected{{Index: 0, Text: text}}, "")
}

// openSession shows sess, replacing or refusing the current one.
func (s *Surface) openSession(sess *launcheripc.Session) {
	if sess.Options.Run != nil {
		s.runRow(sess)
		return
	}
	for _, v := range s.liveViews() {
		// The bind that opened a view closes it; anything else asking
		// for the screen takes it only when it says -replace.
		switch {
		case v.wants(sess.Options):
			v.dismiss()
			sess.Reply(launcheripc.Cancelled())
			return
		case !sess.Replace:
			sess.Reply(launcheripc.Busy())
			return
		}
		v.dismiss()
	}
	if s.cur != nil {
		if !sess.Replace {
			sess.Reply(launcheripc.Busy())
			return
		}
		s.end(launcheripc.Cancelled())
	}
	if wantsSearch(sess.Options) && s.d.Search != nil {
		s.openPanel(sess)
		return
	}
	if wantsPicker(sess.Options) {
		s.openPicker(sess)
		return
	}
	if wantsEmojiGrid(sess.Options) {
		s.openEmojiGrid(sess)
		return
	}
	cfg := s.d.Config()
	setup := buildSession(sess.Options, cfg, sess.Rows, setupDeps{
		clipboard: s.d.Clipboard, vault: s.d.Vault, openHistory: s.d.OpenHistory,
		files: func() modes.FileIndex { return s.files.get(cfg.Launcher.Search) }, showItem: s.d.ShowItem,
		spawner: s.d.Spawner, apps: s.d.Apps, home: s.d.Home, windows: s.d.Windows, now: s.d.Now, getenv: s.d.Getenv, emoji: s.d.Emoji,
	})
	dialog := setup.ui.errorMessage != nil
	var esess *engine.Session
	if !dialog {
		var err error
		esess, err = engine.NewSession(setup.modes, setup.matcher)
		if err != nil {
			log.Printf("launcher: no usable modes in session request: %v", err)
			// The one thing lys-shell's launcher calls a menu error: it was
			// asked for a menu it cannot build.
			s.d.FireHook(setup.ui.hooks.MenuError, engine.HookContext{Error: "no usable modes"})
			sess.Reply(launcheripc.Cancelled())
			s.closeHistory(setup.history)
			return
		}
		esess.SetCompleter(setup.ui.completer)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &active{
		sess: sess, ui: setup.ui, history: setup.history, dialog: dialog, dump: sess.Options.Dump,
		thumbs: engine.NewThumbnailer(s.thumbs, s.d.MIME), ctx: ctx, cancel: cancel,
		keys: compileKeys(setup.ui.keybindings), mouse: compileMouse(setup.ui.mouseBindings),
	}
	a.quickLook = accelsFor(a.keys, keyQuickLook)
	a.preview = newPreviewLoader(s.d, s.work.Go, s.previewSources())
	s.multi = multiSelect{picked: map[uint32]bool{}, ballotSelected: setup.ui.ballotSelected, ballotUnselected: setup.ui.ballotUnselected}
	s.model.update(nil, nil)
	s.sel = -1
	s.cur = a
	if esess != nil {
		a.act = startActor(s.work.Go, esess, actorStart{mode: setup.initialMode, query: deref(setup.ui.filter, "")}, actorOut{sink: &sessionSink{s: s, a: a}, deliver: s.d.Invoke})
	}
	a.views = s.buildViews(a)
	if a.dump {
		return
	}
	s.reveal(a)
}

// sessionSink delivers one session's engine events, dropping any that
// arrive after the session ended.
type sessionSink struct {
	s *Surface
	a *active
}

func (k *sessionSink) live() bool { return k.s.cur == k.a }

func (k *sessionSink) onState(st engineState) {
	if k.live() {
		k.s.onState(st)
	}
}

func (k *sessionSink) onMatches(m engineMatches) {
	if k.live() {
		k.s.onMatches(m)
	}
}

func (k *sessionSink) onAction(act engine.Action) {
	if k.live() {
		k.s.onAction(act)
	}
}

func (k *sessionSink) onPreview(p enginePreview) {
	if k.live() {
		k.s.onPreview(p)
	}
}

func (k *sessionSink) onRowActions(m engineRowActions) {
	if k.live() {
		k.s.onRowActions(m)
	}
}

// onMatches applies new matches: the list swaps, the selection
// lands where the session asked, -select/-selected-row apply once, and
// -auto-select accepts a lone result.
func (s *Surface) onMatches(m engineMatches) {
	a := s.cur
	previous := s.sel
	s.model.update(m.items, m.matched)
	a.views.SetRows(s.model.len())
	a.views.showPane(a.previews && s.model.len() > 0)
	if n := s.model.len(); n > 0 {
		target := 0
		switch {
		case a.pending.at != nil:
			target = min(*a.pending.at, n-1)
		case a.pending.keep:
			target = min(max(previous, 0), n-1)
		}
		s.selectRow(target)
		s.applyOneShotSelection()
		if i, ok := s.model.itemIndex(0); ok && a.ui.autoSelect && n == 1 && a.views.Entry.Text() != "" {
			s.send(cmdRunRowAction{index: i, verb: engine.ActivateDefault{}})
		}
	} else {
		s.selectRow(-1)
	}
	s.schedulePreview()
	s.resize()
	s.armDump()
}

// onState applies the session state: prompt, message, tabs, the selection intent, the
// multi-select flag, and the filter a script reload clears.
func (s *Surface) onState(st engineState) {
	a := s.cur
	s.multi.enabled = st.multi
	if !st.multi {
		clear(s.multi.picked)
	}
	if st.afterActivate && !st.keepFilter && a.views.Entry.Text() != "" {
		a.views.Entry.SetText("")
	}
	switch {
	case st.newSelection != nil:
		at := int(*st.newSelection)
		a.pending = pendingSelection{at: &at}
	case st.keepSelection:
		a.pending = pendingSelection{keep: true}
	default:
		a.pending = pendingSelection{}
	}
	a.previews = st.previews && !a.dump && s.d.Config().Launcher.Search.Previews
	a.stateGen++
	a.modePrompt = st.prompt
	a.masked = st.password
	a.views.SetMasked(a.ui.password || st.password)
	// A state arrives on every reload, so the hook fires on a change of
	// mode, not on being told the mode again.
	name := ""
	if st.activeMode >= 0 && st.activeMode < len(st.modeNames) {
		name = st.modeNames[st.activeMode]
	}
	if name != "" && name != a.modeName {
		s.d.FireHook(a.ui.hooks.ModeChanged, engine.HookContext{Input: a.hookInput(), Mode: name})
	}
	a.modeName = name
	a.views.SetChip(deref(a.ui.prompt, launcherview.ModeName(st.prompt, a.ui.displayNames)))
	message := st.message
	if a.ui.errorMessage != nil {
		message = a.ui.errorMessage
	} else if a.ui.mesg != nil {
		message = a.ui.mesg
	}
	a.views.showMessage(message)
	if a.ui.look.Sidebar {
		a.views.SetTabs(st.modeNames, a.ui.displayNames, st.activeMode, func(i int) { s.send(cmdModeTo{index: i}) })
	}
	s.resize()
}

// onAction applies the engine's terminal and input actions.
func (s *Surface) onAction(act engine.Action) {
	filter := s.cur.views.Entry.Text()
	switch v := act.(type) {
	case engine.ActionClose:
		s.end(launcheripc.Result(0, nil, filter))
	case engine.ActionExit:
		sel := make([]launcheripc.Selected, len(v.Selected))
		for i, x := range v.Selected {
			sel[i] = launcheripc.Selected{Index: x.Index, Text: x.Text}
		}
		s.end(launcheripc.Result(v.Code, sel, filter))
	case engine.ActionType:
		s.cur.afterClose = func() { s.typeOnceClosed(v.Text, 0) }
		s.end(launcheripc.Result(0, []launcheripc.Selected{{Index: 0, Text: v.Text}}, filter))
	case engine.ActionPaste:
		s.cur.afterClose = s.pasteOnceClosed
		s.end(launcheripc.Result(0, nil, filter))
	case engine.ActionSetInput:
		s.cur.views.Entry.SetText(v.Text)
	case engine.ActionCopy:
		s.copyPick(v.Text)
		s.end(launcheripc.Result(0, []launcheripc.Selected{{Index: 0, Text: v.Text}}, filter))
	}
}

// applyOneShotSelection applies -selected-row,
// else -select, on the session's first populated list.
func (s *Surface) applyOneShotSelection() {
	a := s.cur
	switch {
	case a.ui.selectedRow != nil:
		s.selectRow(min(int(*a.ui.selectedRow), s.model.len()-1))
		a.ui.selectedRow = nil
	case a.ui.selectRow != nil:
		if pos, ok := s.model.findPosition(*a.ui.selectRow); ok {
			s.selectRow(pos)
		}
		a.ui.selectRow = nil
	}
}

// selectRow moves the selection, firing -on-selection-changed when it
// changed.
func (s *Surface) selectRow(pos int) {
	if pos == s.sel {
		return
	}
	s.sel = pos
	if s.cur != nil {
		s.cur.views.List.SetSelected(pos)
		s.fireSelectionHook()
		s.schedulePreview()
	}
}

// schedulePreview asks the mode for the selected row's preview once the
// selection rests. The row already loading or shown stands; any other
// row's wait and load are dropped.
func (s *Surface) schedulePreview() {
	a := s.cur
	if a == nil || !a.views.pane.box.Visible() {
		return
	}
	item, ok := s.model.itemIndex(s.sel)
	key := rowKey{gen: a.stateGen, item: item}
	if ok && a.previewing != nil && a.previewing.key == key {
		return
	}
	ctx := a.preview.start(a.ctx)
	if !ok {
		a.previewing = nil
		a.views.pane.show(engine.Preview{}, engine.PreviewContent{}, nil)
		s.closeQuickLook()
		return
	}
	req := &rowPreviewRequest{key: key, ctx: ctx}
	a.previewing = req
	a.preview.settle(func() { s.askPreview(req) })
	if a.lookWanted {
		s.askPreviewNow(req)
	}
}

// askPreview asks the mode for req's row, once.
func (s *Surface) askPreview(req *rowPreviewRequest) {
	if req.asked {
		return
	}
	req.asked = true
	s.send(cmdPreview{index: req.key.item, key: req.key})
}

// askPreviewNow asks for req's row without waiting for the selection to
// rest.
func (s *Surface) askPreviewNow(req *rowPreviewRequest) {
	s.cur.preview.hurry()
	s.askPreview(req)
}

// onPreview loads the mode's description of the row still asked for.
func (s *Surface) onPreview(p enginePreview) {
	a := s.cur
	req := a.previewing
	if req == nil || req.key != p.key || req.ctx.Err() != nil {
		return
	}
	a.landed = p
	if a.lookWanted {
		s.showQuickLook(p)
	}
	if !p.ok {
		a.views.pane.show(engine.Preview{}, engine.PreviewContent{}, nil)
		return
	}
	a.preview.fetch(req.ctx, a.views.pane, p.preview, func(c engine.PreviewContent, err error) {
		a.views.pane.show(p.preview, c, err)
		s.resize()
	})
}

// toggleQuickLook opens Quick Look on the selected row, or closes it:
// a row whose preview has landed shows at once, any other once its
// preview lands, asked for without waiting for the selection to rest.
func (s *Surface) toggleQuickLook() {
	a := s.cur
	if a.lookWanted {
		s.closeQuickLook()
		return
	}
	req := a.previewing
	if req == nil {
		return
	}
	a.lookWanted = true
	if a.landed.key == req.key {
		s.showQuickLook(a.landed)
		return
	}
	s.askPreviewNow(req)
}

// showQuickLook shows p, the selected row's preview, in Quick Look; a
// row Quick Look does not show closes it.
func (s *Surface) showQuickLook(p enginePreview) {
	a := s.cur
	if !p.ok || !a.views.ql.show(a.ctx, p.key, p.preview, a.preview.sources) {
		s.closeQuickLook()
	}
}

// closeQuickLook closes Quick Look, showing or waiting for its row.
func (s *Surface) closeQuickLook() {
	a := s.cur
	a.lookWanted = false
	a.views.ql.close()
}

// fireSelectionHook runs -on-selection-changed for the selected row.
func (s *Surface) fireSelectionHook() {
	a := s.cur
	if a.decided || a.ui.hooks.SelectionChanged == "" {
		return
	}
	text := s.model.textAt(s.sel)
	s.d.FireHook(a.ui.hooks.SelectionChanged, engine.HookContext{Input: a.hookInput(), Entry: text, Mode: a.modeName})
}

// hookInput is the typed text a hook is told: nothing while the mode
// asks for a secret.
func (a *active) hookInput() string {
	if a.masked {
		return ""
	}
	return a.views.Entry.Text()
}

// decide marks the session decided and runs command, the decision
// hook -on-entry-accepted or -on-menu-canceled, about entry.
func (s *Surface) decide(command, entry string) {
	a := s.cur
	a.decided = true
	s.d.FireHook(command, engine.HookContext{Input: a.hookInput(), Entry: entry, Mode: a.modeName})
}

// doToRow does verb to item, the one path the keys and a row's context
// menu take: a verb that accepts the row announces it to
// -on-entry-accepted first.
func (s *Surface) doToRow(item uint32, verb engine.RowVerb) {
	if verb.Accepts() {
		s.decide(s.cur.ui.hooks.EntryAccepted, s.model.textOf(item))
	}
	s.send(cmdRunRowAction{index: item, verb: verb})
}

// doToSelected does verb to the selected row; with none selected it
// does nothing.
func (s *Surface) doToSelected(verb engine.RowVerb) {
	if i, ok := s.model.itemIndex(s.sel); ok {
		s.doToRow(i, verb)
	}
}

// onKey runs a key binding's action.
func (s *Surface) onKey(b keyBinding) {
	a := s.cur
	if a == nil {
		return
	}
	if a.dialog {
		// -e: any bound action dismisses with success.
		s.end(launcheripc.Result(0, nil, ""))
		return
	}
	switch b.action {
	case keyCancel:
		s.decide(a.ui.hooks.MenuCanceled, s.model.textAt(s.sel))
		s.end(launcheripc.Cancelled())
	case keyAccept:
		picked := make([]uint32, 0, len(s.multi.picked))
		for i := range s.multi.picked {
			picked = append(picked, i)
		}
		slices.Sort(picked)
		switch {
		case len(picked) > 0:
			s.decide(a.ui.hooks.EntryAccepted, s.model.textAt(s.sel))
			s.send(cmdActivateMulti{indices: picked})
		case s.model.len() == 0:
			s.acceptCustom()
		default:
			s.doToSelected(engine.ActivateDefault{})
		}
	case keyAcceptAlt:
		if s.multi.enabled {
			// rofi multi-select: Shift+Enter toggles and advances.
			s.togglePicked()
			s.moveSelection(1)
		} else {
			s.doToSelected(engine.ActivateAlt{})
		}
	case keyAcceptCustom:
		s.acceptCustom()
	case keyCustom:
		if i, ok := s.model.itemIndex(s.sel); ok {
			s.doToRow(i, engine.ActivateKbCustom{N: b.custom})
		} else {
			s.send(cmdActivate{target: engine.NoRow, kind: engine.ActivateKbCustom{N: b.custom}})
		}
	case keyDeleteEntry:
		s.doToSelected(engine.DeleteRow{})
	case keyModeNext:
		s.send(cmdModeNext{})
	case keyModePrevious:
		s.send(cmdModePrevious{})
	case keyModeComplete:
		s.send(cmdModeComplete{})
	case keyRowUp:
		s.moveSelection(-1)
	case keyRowDown:
		s.moveSelection(1)
	case keyRowFirst:
		if s.model.len() > 0 {
			s.selectRow(0)
		}
	case keyRowLast:
		if n := s.model.len(); n > 0 {
			s.selectRow(n - 1)
		}
	case keyPagePrev:
		s.moveSelection(-a.ui.look.Lines)
	case keyPageNext:
		s.moveSelection(a.ui.look.Lines)
	case keyQuickLook:
		s.toggleQuickLook()
	}
}

// onMouse runs a mouse action: a click accepts the row it landed on, not
// whatever was selected when the press came.
func (s *Surface) onMouse(action mouseAction, row int) {
	switch action {
	case mouseSelect:
		if row >= 0 {
			s.selectRow(row)
		}
	case mouseAccept:
		if row >= 0 {
			s.selectRow(row)
		}
		s.onKey(keyBinding{action: keyAccept})
	case mouseAcceptCustom:
		s.onKey(keyBinding{action: keyAcceptCustom})
	case mouseRowUp:
		s.moveSelection(-1)
	case mouseRowDown:
		s.moveSelection(1)
	}
}

// rowPressed runs the button bindings for press on row pos; an unbound
// secondary button opens the row's context menu where it landed.
func (s *Surface) rowPressed(pos int, press widget.PointerEvent) {
	if s.cur == nil {
		return
	}
	button := gdkButton(press.Button)
	actions := lookupButton(s.cur.mouse, button, press.Clicks, mouseMods(press.Mods))
	if len(actions) == 0 && button == engine.MouseSecondary {
		s.askRowMenu(pos, press.At)
		return
	}
	for _, act := range actions {
		s.onMouse(act, pos)
	}
}

// askRowMenu selects the row at pos and asks the mode what it does to
// it, for a context menu opening at the pixel at.
func (s *Surface) askRowMenu(pos int, at widget.Point) {
	a := s.cur
	item, ok := s.model.itemIndex(pos)
	if a.act == nil || !ok {
		return
	}
	s.selectRow(pos)
	a.menuAsked = &rowMenuRequest{key: rowKey{gen: a.stateGen, item: item}, at: at}
	s.send(cmdRowActions{key: a.menuAsked.key})
}

// openSelectedRowMenu asks for the selected row's context menu, opening
// over the row's middle: false when no row is selected and in view.
func (s *Surface) openSelectedRowMenu() bool {
	b, ok := s.cur.views.List.RowBounds(s.sel)
	if !ok {
		return false
	}
	s.askRowMenu(s.sel, widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	return true
}

// onRowActions opens the menu of the row still asked for, of the state
// it was asked in: one entry per action the mode names, none opening
// nothing.
func (s *Surface) onRowActions(m engineRowActions) {
	a := s.cur
	asked := a.menuAsked
	if asked == nil || asked.key != m.key {
		return
	}
	a.menuAsked = nil
	if a.stateGen != m.key.gen {
		return
	}
	items := make([]widget.MenuItem, len(m.actions))
	for i, action := range m.actions {
		items[i] = widget.MenuItem{Label: action.Label, OnClick: func() { s.runRowAction(a, m.key, action.Verb) }}
	}
	widget.OpenContextMenuAt(a.views.List, s.d.Font, asked.at, items)
}

// runRowAction does verb to the row key names, unless the session ended
// or its list was reloaded since the menu opened.
func (s *Surface) runRowAction(a *active, key rowKey, verb engine.RowVerb) {
	if s.cur != a || a.stateGen != key.gen {
		return
	}
	s.doToRow(key.item, verb)
}

// listScrolled runs the wheel bindings; false lets the list scroll.
func (s *Surface) listScrolled(dy int, mods engine.MouseModifiers) bool {
	if s.cur == nil || dy == 0 {
		return false
	}
	dir := engine.ScrollDown
	if dy < 0 {
		dir = engine.ScrollUp
	}
	actions := lookupScroll(s.cur.mouse, dir, mods)
	for _, act := range actions {
		s.onMouse(act, -1)
	}
	return len(actions) > 0
}

// keyCaptured is the capture-phase key path: a bound key acts, every
// other key reaches the entry.
func (s *Surface) keyCaptured(press app.Accel) bool {
	if s.cur == nil {
		return false
	}
	if s.cur.lookWanted && quickLookCaptured(press, s.cur.quickLook, s.closeQuickLook, s.moveSelection) {
		return true
	}
	if b, ok := lookupKey(s.cur.keys, press); ok {
		s.onKey(b)
		return true
	}
	return slices.Contains(contextMenuKeys, press) && s.openSelectedRowMenu()
}

// togglePicked flips the selected row in the multi-select set.
func (s *Surface) togglePicked() {
	i, ok := s.model.itemIndex(s.sel)
	if !ok {
		return
	}
	if s.multi.picked[i] {
		delete(s.multi.picked, i)
	} else {
		s.multi.picked[i] = true
	}
	s.cur.views.List.Refresh(s.sel)
}

// moveSelection moves the selection: single steps wrap under -cycle, the
// rest clamp.
func (s *Surface) moveSelection(delta int) {
	n := s.model.len()
	if n == 0 {
		return
	}
	cur := max(s.sel, 0)
	var target int
	if s.cur.ui.cycle && (delta == 1 || delta == -1) {
		target = ((cur+delta)%n + n) % n
	} else {
		target = min(max(cur+delta, 0), n-1)
	}
	s.selectRow(target)
}

// acceptCustom accepts the typed text, announced to
// -on-entry-accepted.
func (s *Surface) acceptCustom() {
	typed := s.cur.views.Entry.Text()
	s.decide(s.cur.ui.hooks.EntryAccepted, s.cur.hookInput())
	s.send(cmdActivate{target: engine.NoRow, kind: engine.ActivateCustom{Text: typed}})
}

// send hands c to the session's engine. A session that ended takes
// nothing; a -e dialog has no engine, and a command for one is a bug.
func (s *Surface) send(c engineCmd) {
	a := s.cur
	if a == nil {
		return
	}
	if a.act == nil {
		panic(fmt.Sprintf("launcher: %T sent to a -e dialog, which has no engine", c))
	}
	a.act.send(c)
}

// armDump schedules the -dump reply once the matches settle.
func (s *Surface) armDump() {
	a := s.cur
	if !a.dump {
		return
	}
	if a.dumpStop != nil {
		a.dumpStop()
	}
	a.dumpStop = s.d.After(dumpDebounce, func() {
		if s.cur == a {
			s.end(launcheripc.Dump(s.model.texts()))
		}
	})
}

// end ends the live session answering the CLI with frame.
func (s *Surface) end(frame launcheripc.ServerFrame) {
	s.endWith(func(sess *launcheripc.Session) { sess.Reply(frame) })
}

// releaseCurrent ends the live session for a client that went away.
func (s *Surface) releaseCurrent() { s.endWith((*launcheripc.Session).Release) }

// endWith ends the live session: stop the engine, answer the CLI with
// answer, close the surface.
func (s *Surface) endWith(answer func(*launcheripc.Session)) {
	a := s.cur
	if a == nil {
		return
	}
	s.cur = nil
	if a.act != nil {
		a.act.stop()
	}
	if a.dumpStop != nil {
		a.dumpStop()
	}
	a.preview.close()
	a.views.ql.close()
	a.cancel()
	answer(a.sess)
	s.closeHistory(a.history)
	if a.win != nil {
		// The panel plays its exit, then the surface goes; a new session
		// meanwhile opens its own.
		a.views.motion.close(s.d.Config().Animations, func() {
			a.win.Close()
			if a.afterClose != nil {
				a.afterClose()
			}
		})
	}
	clear(s.multi.picked)
	s.model.update(nil, nil)
	s.sel = -1
}

// copyPick puts what was picked on the clipboard. The session it was
// picked in ends whatever comes of it, so a failure is logged.
func (s *Surface) copyPick(text string) { copyTo(s.d.Copy)(text) }

// copyTo is clipboard with a failure logged; nil copies nothing.
func copyTo(clipboard func(string) error) func(text string) {
	return func(text string) {
		if clipboard == nil {
			return
		}
		if err := clipboard(text); err != nil {
			log.Printf("launcher: copy: %v", err)
		}
	}
}

// typeOnceClosed enters text in the window the closed surface leaves
// focused, the caret left caretBack characters before its end. A failure
// copies it instead, so the pick is not lost.
func (s *Surface) typeOnceClosed(text string, caretBack int) {
	if s.d.Type == nil {
		return
	}
	s.d.After(typeSettle, func() {
		s.work.Go(func() {
			err := s.d.Type(text, caretBack)
			if err == nil {
				return
			}
			log.Printf("launcher: cannot enter the pick, copying it instead: %v", err)
			s.d.Invoke(func() { s.copyPick(text) })
		})
	})
}

// pasteOnceClosed pastes the clipboard into the window the closed
// surface leaves focused. What it would paste is on the clipboard
// already, so a failure leaves it there to paste by hand.
func (s *Surface) pasteOnceClosed() {
	if s.d.Paste == nil {
		return
	}
	s.d.After(typeSettle, func() {
		s.work.Go(func() {
			if err := s.d.Paste(); err != nil {
				log.Printf("launcher: cannot paste the pick, it stays on the clipboard: %v", err)
			}
		})
	})
}

// scale is the device scale to decode icons for.
// outputFor is the output launcher.monitor names; empty is the focused
// output, the compositor's choice. A name no output has is said in the
// log and the launcher still opens: it may be how you would fix it.
func (s *Surface) outputFor(name string) *app.Output {
	if name == "" || s.d.Outputs == nil {
		return nil
	}
	for _, o := range s.d.Outputs() {
		if o.Name == name {
			return o
		}
	}
	log.Printf("launcher: no output named %q (launcher.monitor): using the focused one", name)
	return nil
}

// lookOutput is the output a session shows on, which Quick Look's
// window fits to: launcher.monitor's, else the compositor's focused
// one, else the first.
func (s *Surface) lookOutput() *app.Output {
	if o := s.outputFor(s.d.Config().Launcher.Monitor); o != nil {
		return o
	}
	if s.d.Outputs == nil {
		return nil
	}
	outs := s.d.Outputs()
	if s.d.FocusedOutput != nil {
		if name, ok := s.d.FocusedOutput(); ok {
			for _, o := range outs {
				if o.Name == name {
					return o
				}
			}
		}
	}
	return quicklook.FirstOutput(outs)
}

// reveal maps the surface, focuses the entry and plays the panel's enter.
func (s *Surface) reveal(a *active) {
	cfg := s.d.Config()
	win, err := s.d.Open(a.views.layer(s.outputFor(cfg.Launcher.Monitor), cfg.Styling.Translucent(), panelInput{
		keys: s.keyCaptured,
		outside: func() {
			if s.cur == a && a.lookWanted {
				s.closeQuickLook()
				return
			}
			s.onKey(keyBinding{action: keyCancel})
		},
		closed: func() {
			// The compositor took the surface away (output gone).
			if s.cur == a {
				a.win = nil
				s.end(launcheripc.Cancelled())
			}
		},
	}))
	if err != nil {
		log.Printf("launcher: cannot map the surface: %v", err)
		s.end(launcheripc.Cancelled())
		return
	}
	a.win = win
	if err := win.SetFocus(a.views.Entry); err != nil {
		log.Printf("launcher: cannot focus the entry: %v", err)
		s.end(launcheripc.Cancelled())
		return
	}
	a.views.motion.open(cfg.Animations)
}

// resize sends the panel toward its size for what the session now shows.
func (s *Surface) resize() {
	if a := s.cur; a != nil && a.win != nil {
		a.views.retarget()
	}
}

// resolveWidth is [launcher] width unless -width
// overrode it, a percent against the monitor and a character count
// against the font's advance of "0".
func (s *Surface) resolveWidth(ui uiSettings) int {
	w := ui.widthOverride
	if w == nil {
		return max(ui.look.Width, 1)
	}
	switch w.Unit {
	case launcheripc.WidthPixels:
		return max(int(w.Value), 1)
	case launcheripc.WidthPercent:
		monitor := ui.look.Width
		if s.d.MonitorWidth != nil {
			if m := s.d.MonitorWidth(); m > 0 {
				monitor = m
			}
		}
		return max(int(float64(monitor)*w.Value/100), 1)
	case launcheripc.WidthChars:
		advance := max(int(math.Ceil(s.d.Font.Shape("0", launcherview.FontPx()).Advance())), 1)
		return max(advance*int(w.Value), 1)
	}
	return max(ui.look.Width, 1)
}

// closeHistory closes off the loop, behind whatever the session's actor is
// still doing with the database.
func (s *Surface) closeHistory(h *engine.History) {
	if h == nil {
		return
	}
	s.work.Go(func() {
		if err := h.Close(); err != nil {
			log.Printf("launcher: close the history: %v", err)
		}
	})
}
