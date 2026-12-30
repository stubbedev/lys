package launcher

import (
	"context"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rivo/uniseg"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/xkb"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/bindings"
	"github.com/stubbedev/lys/shell/service/launcher/charnames"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// SearchMode is the mode name that opens the search panel rather than a
// rofi session: `-show search`.
const SearchMode = "search"

// UnicodeMode is the mode name that opens the search panel on every named
// Unicode character.
const UnicodeMode = "unicode"

// SelectionMode is the mode name that opens the search panel on what can
// be done with the primary selection.
const SelectionMode = "selection"

// wantsSearch reports a session asking for the panel.
func wantsSearch(o launcheripc.SessionOptions) bool {
	return !o.Dmenu && o.ErrorMessage == nil && o.Mode != nil && (*o.Mode == SearchMode || *o.Mode == UnicodeMode || *o.Mode == SelectionMode)
}

// panel is one search session on the UI loop: the widgets, the frame
// they show, and the engine behind them.
type panel struct {
	s    *Surface
	sess *launcheripc.Session
	eng  *search.Engine
	v    *panelViews
	win  Window
	// focused is the field with the keyboard.
	focused widget.Widget
	// stopScale ends following the window's scale.
	stopScale func()
	ctx       context.Context
	cancel    context.CancelFunc
	frame     search.Frame
	sel       int
	depth     int
	selBack   []string
	// moved is the person having chosen a row for this query: only then do
	// rows arriving late leave the selection where it is. Otherwise the
	// best row takes it, or typing fast and pressing Enter would take the
	// web search fallback, the first row to exist.
	moved bool
	// querySeq numbers the edits of the field sent to the engine.
	querySeq uint64
	// actions caches the selected row's actions, for the entry they were
	// listed for: typing rarely changes the top row, and listing them
	// builds closures.
	actions     []search.Action
	actionsFor  *search.Entry
	actionCache map[*search.Entry][]search.Action
	// accept is an Enter pressed before the rows for the typed text
	// arrived: it runs when they do, so typing fast and pressing Enter
	// takes the row the text finds, not the row showing when the key
	// came.
	accept      int
	acceptArmed bool
	notice      string
	// confirmed is what was just done, shown until stopConfirm's timer.
	confirmed    string
	stopConfirm  func()
	closing      bool
	preview      *previewLoader
	previewFor   string
	previewEntry *search.Entry
	// quickLook are the keys that open and close Quick Look.
	quickLook []app.Accel
	// marks are the rows marked to act on together, in the order they
	// were.
	marks []search.Mark
	// afterClose runs once the surface has gone and the keyboard with it.
	afterClose func()
}

// openPanel starts a search session on the level its mode opens.
func (s *Surface) openPanel(sess *launcheripc.Session) {
	cfg := s.d.Config()
	s.showPanel(sess, cfg, s.panelRoot(sess.Options, cfg), nil)
}

// panelRoot is the level a session asking for o opens on, its field
// and placeholder as o asks.
func (s *Surface) panelRoot(o launcheripc.SessionOptions, cfg *config.Config) *search.Level {
	var root *search.Level
	switch *o.Mode {
	case UnicodeMode:
		root = search.CharactersLevel(charnames.Shared)
	case SelectionMode:
		root = search.NewSelectionRoot(cfg.Launcher.Search, s.d.Search(), s.d.Home)
	default:
		root = s.searchRoot(cfg)
	}
	if o.Filter != nil {
		root.Query = *o.Filter
	}
	if o.Prompt != nil {
		root.Placeholder = *o.Prompt
	}
	return root
}

// searchRoot is the search panel's root as cfg builds it.
func (s *Surface) searchRoot(cfg *config.Config) *search.Level {
	deps := s.d.Search()
	deps.Sources = s.sources
	deps.AI.Pictures = chatPictures{src: s.previewSources()}
	if slices.ContainsFunc(cfg.Launcher.Search.Providers, readsFileIndex) {
		deps.Files = s.files.get(cfg.Launcher.Search)
	}
	return search.NewRoot(cfg.Launcher.Search, cfg.Power, deps, s.d.Home)
}

// showPanel shows the search panel for sess on root, then does what then
// asks (nil: nothing).
func (s *Surface) showPanel(sess *launcheripc.Session, cfg *config.Config, root *search.Level, then search.Outcome) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &panel{
		s: s, sess: sess, ctx: ctx, cancel: cancel, sel: -1,
		preview:   newPreviewLoader(s.d, s.work.Go, s.previewSources()),
		quickLook: accelsFor(compileKeys(bindings.Keys(bindings.Merge(cfg.Launcher.Keybindings, sess.Options.KbOverrides))), keyQuickLook),
	}
	s.panel = p
	p.v = s.panelViewsFor(p, cfg)
	win, err := s.d.Open(p.v.layer(s.outputFor(cfg.Launcher.Monitor), cfg.Styling.Translucent(), panelInput{
		keys: p.keyCaptured,
		outside: func() {
			if p.v.large.shown() {
				p.hideLargeType()
				return
			}
			if p.v.ql.shown() {
				p.v.ql.close()
				return
			}
			p.dismiss()
		},
		closed: func() {
			if s.panel == p {
				p.win = nil
				p.dismiss()
			}
		},
	}))
	if err != nil {
		log.Printf("launcher: cannot map the surface: %v", err)
		p.dismiss()
		return
	}
	p.win = win
	p.v.list.setScale(win.Scale())
	p.stopScale = win.OnScaleChanged(p.v.list.setScale)
	if err := win.SetFocus(p.v.Entry); err != nil {
		log.Printf("launcher: cannot focus the entry: %v", err)
		p.dismiss()
		return
	}
	p.focused = p.v.Entry
	p.v.Entry.SetPlaceholder(root.Placeholder)
	p.eng = search.Start(search.EngineDeps{Spawn: s.work.Go, Root: root, Then: then, OpenFrecency: s.learns(cfg), Sink: panelSink{p}, Deliver: s.d.Invoke})
	p.v.motion.open(cfg.Animations)
}

// learns opens what the search learned from the picks, nil when cfg has the
// launcher keep no history.
func (s *Surface) learns(cfg *config.Config) func() (*search.Frecency, error) {
	if !cfg.Launcher.History.Enable || s.d.OpenFrecency == nil {
		return nil
	}
	return s.openFrecency
}

// readsFileIndex reports a source that reads the shell's file index:
// file-contents follows the content roots through its watches.
func readsFileIndex(p config.LauncherSearchProvider) bool {
	return p == config.SearchFiles || p == config.SearchProjects || p == config.SearchFileContents
}

// panelViewsFor is the views kept from the last panel, unless the config
// changed since or that panel's surface is still leaving.
func (s *Surface) panelViewsFor(p *panel, cfg *config.Config) *panelViews {
	if s.views == nil || s.views.cfg != cfg || s.views.p != nil {
		s.views = newPanelViews(s.d, s.lookWindows, cfg, s.work.Go)
	}
	s.views.bind(p, s.work.Go, s.d.Invoke)
	return s.views
}

// panelSink delivers engine results to a panel still showing.
type panelSink struct{ p *panel }

func (k panelSink) live() bool { return k.p.s.panel == k.p && !k.p.closing }

// Results implements search.Sink.
func (k panelSink) Results(f search.Frame) {
	if k.live() {
		k.p.results(f)
	}
}

// Finish implements search.Sink.
func (k panelSink) Finish(o search.Ending) {
	if k.live() {
		k.p.finish(o)
	}
}

// Notice implements search.Sink.
func (k panelSink) Notice(m string) {
	if k.live() {
		k.p.notice = m
		k.p.v.setFooter(k.p)
	}
}

// ActionKept implements search.KeptSink: an action left the panel open.
func (k panelSink) ActionKept() {
	if k.live() {
		k.p.clearBuffer()
	}
}

// results shows a new list: the field if the level changed, the
// selection where it belongs, the height to spring to.
func (p *panel) results(f search.Frame) {
	prev := p.frame
	selectedID := ""
	if p.sel >= 0 && p.sel < len(prev.Rows) && prev.Rows[p.sel].Entry != nil {
		selectedID = prev.Rows[p.sel].Entry.ID
	}
	switch {
	case f.Depth > p.depth:
		p.selBack = append(p.selBack, selectedID)
		selectedID = ""
	case f.Depth < p.depth:
		selectedID = ""
		if n := len(p.selBack); n > 0 {
			selectedID = p.selBack[n-1]
			p.selBack = p.selBack[:n-1]
		}
	case !f.Late && f.Query != prev.Query:
		selectedID = ""
		p.moved = false
	case f.Late && !p.moved:
		selectedID = ""
	}
	p.depth = f.Depth
	p.frame = f
	p.v.hl.Set(f.Query)
	p.notice = ""
	p.v.setLevel(f)
	if f.SetField && f.QuerySeq >= p.querySeq {
		p.v.setField(f.Field)
	}
	p.focusField()
	sel := firstItem(f.Rows)
	if selectedID != "" {
		if at := rowIndexOf(f.Rows, selectedID); at >= 0 {
			sel = at
		}
	}
	p.takeSelection(sel)
	if f.Late {
		p.v.people.keep(f.Rows)
	} else {
		p.v.people.close()
	}
	p.v.list.setRows(f.Rows, p.sel)
	p.v.setHasPreview(hasPreview(f.Rows), p)
	p.v.setFooter(p)
	p.v.retarget(p)
	// Nothing reads the old rows now: the list took the new ones.
	if p.eng != nil {
		p.eng.Recycle(prev.Rows)
	}
	if p.acceptArmed && f.Query == p.v.Entry.Text() {
		p.acceptArmed = false
		p.activate(p.accept)
	}
}

// focusField gives the keyboard to the field that is typed in now.
func (p *panel) focusField() {
	field := p.v.typedIn()
	if field == p.focused || p.win == nil {
		return
	}
	if err := p.win.SetFocus(field); err != nil {
		log.Printf("launcher: cannot focus the field: %v", err)
		return
	}
	p.focused = field
}

// confirmFor is how long the footer says what was just done.
const confirmFor = 1500 * time.Millisecond

// confirm says in the footer what was just done, for a moment.
func (p *panel) confirm(done string) {
	if p.stopConfirm != nil {
		p.stopConfirm()
	}
	p.confirmed = done
	p.v.setFooter(p)
	p.stopConfirm = p.s.d.After(confirmFor, func() {
		p.confirmed = ""
		if !p.closing {
			p.v.setFooter(p)
		}
	})
}

func firstItem(rows []search.Row) int {
	for i, r := range rows {
		if r.Header == "" {
			return i
		}
	}
	return -1
}

func rowIndexOf(rows []search.Row, id string) int {
	for i, r := range rows {
		if r.Header == "" && r.Entry.ID == id {
			return i
		}
	}
	return -1
}

func hasPreview(rows []search.Row) bool {
	for _, r := range rows {
		if r.Header == "" && (r.Entry.Preview.Any() || r.Entry.Glyph != "") {
			return true
		}
	}
	return false
}

// setSelected moves the selection to row i and refreshes what depends
// on it.
func (p *panel) setSelected(i int) {
	if i == p.sel {
		return
	}
	p.adoptSelection(i)
	p.moved = true
	p.v.list.setSelected(i)
	p.v.setFooter(p)
	p.followSelection()
}

// takeSelection selects row i of a frame that just arrived, which shows
// it itself.
func (p *panel) takeSelection(i int) {
	p.adoptSelection(i)
	p.followSelection()
}

// adoptSelection makes row i the selection, with its actions.
func (p *panel) adoptSelection(i int) {
	p.sel = i
	var entry *search.Entry
	if i >= 0 && i < len(p.frame.Rows) {
		entry = p.frame.Rows[i].Entry
	}
	if entry != p.actionsFor {
		p.actionsFor, p.actions = entry, nil
		if entry != nil {
			p.actions = p.actionsOf(p.frame.Rows[i])
		}
	}
}

// followSelection brings the preview and Quick Look to the selection.
func (p *panel) followSelection() {
	p.schedulePreview()
	if p.v.ql.shown() {
		p.showQuickLook()
	}
}

// showPerson opens the card of the selected row's person, and reports whether
// the row has one.
func (p *panel) showPerson() bool {
	row, ok := p.selected()
	if !ok || row.Entry == nil {
		return false
	}
	who := p.v.people.whose(row.Entry.Preview)
	if who == nil {
		return false
	}
	p.v.people.open(p.sel, who)
	return true
}

// showQuickLook shows the selected row in Quick Look, and reports
// whether Quick Look shows it: a row it does not show closes it.
func (p *panel) showQuickLook() bool {
	row, ok := p.selected()
	if !ok || row.Entry == nil || !quickLookable(row.Entry.Preview) {
		p.v.ql.close()
		return false
	}
	return p.v.ql.show(p.ctx, row.Entry.ID, row.Entry.Preview, p.preview.sources)
}

// actionsCacheMax bounds what is remembered between clears.
const actionsCacheMax = 256

// actionsOf lists a row's actions, once per entry: listing builds closures,
// and arrowing over a list revisits the same few rows. An entry is never
// written after it is published, so its pointer is its identity.
func (p *panel) actionsOf(row search.Row) []search.Action {
	if a, ok := p.actionCache[row.Entry]; ok {
		return a
	}
	if p.actionCache == nil || len(p.actionCache) >= actionsCacheMax {
		p.actionCache = make(map[*search.Entry][]search.Action, actionsCacheMax)
	}
	a := row.Actions()
	p.actionCache[row.Entry] = a
	return a
}

// selected is the selected row.
func (p *panel) selected() (search.Row, bool) {
	if p.sel < 0 || p.sel >= len(p.frame.Rows) {
		return search.Row{}, false
	}
	return p.frame.Rows[p.sel], true
}

// move steps the selection over headings, wrapping at the ends.
func (p *panel) move(delta int) {
	rows := p.frame.Rows
	n := len(rows)
	if n == 0 || p.sel < 0 {
		return
	}
	dir := 1
	if delta < 0 {
		dir = -1
		delta = -delta
	}
	at := p.sel
	if delta > 1 {
		// A page clamps; only single steps wrap.
		for range delta {
			next := at + dir
			for next >= 0 && next < n && rows[next].Header != "" {
				next += dir
			}
			if next < 0 || next >= n {
				break
			}
			at = next
		}
		p.setSelected(at)
		return
	}
	for range n {
		at = (at + dir + n) % n
		if rows[at].Header == "" {
			break
		}
	}
	p.setSelected(at)
}

// activate runs action number on the selected row, or holds it until
// the typed text's rows are in.
func (p *panel) activate(action int) {
	if p.eng == nil {
		return
	}
	if p.frame.Query != p.v.Entry.Text() {
		p.accept, p.acceptArmed = action, true
		return
	}
	row, ok := p.selected()
	if !ok {
		if action == 0 && p.frame.CanSubmit {
			p.eng.Submit(p.v.Entry.Text())
		}
		return
	}
	if action < len(p.actions) {
		p.eng.Activate(row.Entry.ID, action)
	}
}

// tab completes the selected row, hands it the query when it takes one,
// asks AI the query when available, or opens its actions.
func (p *panel) tab() {
	row, ok := p.selected()
	if ok {
		if c := row.Entry.Completion; c != "" {
			p.v.Entry.SetText(c)
			return
		}
		if row.TakesQuery() {
			p.eng.PassQuery(row.Entry.ID)
			return
		}
	}
	if p.frame.QuickAI && strings.TrimSpace(p.v.Entry.Text()) != "" {
		p.eng.AskAI()
		return
	}
	if ok {
		p.eng.ShowActions(row.Entry.ID)
	}
}

// keyCaptured is the panel's keyboard: navigation here, everything else
// to the field.
func (p *panel) keyCaptured(press app.Accel) bool {
	if p.closing || p.eng == nil {
		return false
	}
	if p.v.large.shown() {
		if !xkb.KeysymIsModifier(press.Sym) {
			p.hideLargeType()
		}
		return true
	}
	if p.v.ql.shown() && quickLookCaptured(press, p.quickLook, p.v.ql.close, p.move) {
		return true
	}
	if p.frame.Chat != nil {
		return p.v.chat.key(press)
	}
	if slices.Contains(p.quickLook, press) || (press == spaceAccel && p.v.Entry.Text() == "") {
		if p.showPerson() || p.showQuickLook() {
			return true
		}
	}
	k, ok := lookupPanelKey(press)
	if !ok {
		return false
	}
	switch k.do {
	case panelDown:
		p.move(1)
	case panelUp:
		p.move(-1)
	case panelPageDown:
		p.move(p.v.pageRows())
	case panelPageUp:
		p.move(-p.v.pageRows())
	case panelAccept:
		p.activate(0)
	case panelAcceptSecond:
		p.activate(1)
	case panelTab:
		p.tab()
	case panelActions:
		if row, ok := p.selected(); ok {
			p.showActions(row)
		}
	case panelMark:
		p.toggleMark()
	case panelBufferAdd:
		p.addToBuffer()
	case panelBufferAct:
		if len(p.marks) == 0 {
			return false
		}
		p.eng.ShowMarkedActions(p.marks)
	case panelLargeType:
		return p.showLargeType()
	case panelBack:
		p.eng.Back()
	case panelBackspace:
		if p.v.Entry.Text() != "" {
			return false
		}
		switch {
		case p.depth > 0:
			p.eng.Back()
		case p.frame.Scope != "":
			p.eng.Widen()
		default:
			return false
		}
	case panelScope:
		p.eng.Narrow(k.n)
	case panelDelete:
		i := slices.IndexFunc(p.actions, func(a search.Action) bool { return a.Key == search.ActionKeyDelete })
		if i < 0 {
			return false
		}
		p.activate(i)
	case panelNumber:
		if at := p.nthItem(k.n); at >= 0 {
			p.setSelected(at)
			p.activate(0)
		}
	}
	return true
}

// showLargeType shows the selected row's text in Large Type, and
// reports whether there was any to show.
func (p *panel) showLargeType() bool {
	row, ok := p.selected()
	if !ok || row.Entry.LargeType == "" {
		return false
	}
	p.v.large.show(row.Entry.LargeType)
	p.v.root.InvalidateLayout()
	return true
}

// hideLargeType takes Large Type off the screen, the panel under it as
// it was.
func (p *panel) hideLargeType() {
	p.v.large.show("")
	p.v.root.InvalidateLayout()
}

// showActions enters the actions panel of the rows marked, or of row
// while none is.
func (p *panel) showActions(row search.Row) {
	if len(p.marks) > 0 {
		p.eng.ShowMarkedActions(p.marks)
		return
	}
	p.eng.ShowActions(row.Entry.ID)
}

// toggleMark marks the selected row, or unmarks it, and steps to the
// next, as a session taking several rows does; a row that cannot be
// marked stays as it is.
func (p *panel) toggleMark() {
	row, ok := p.selected()
	if !ok {
		return
	}
	mark, ok := row.Mark()
	if !ok {
		return
	}
	if i := slices.IndexFunc(p.marks, row.Marks); i >= 0 {
		p.marks = slices.Delete(p.marks, i, i+1)
	} else {
		p.marks = append(p.marks, mark)
	}
	p.v.list.InvalidateLayout()
	p.v.setBuffer(p)
	p.v.setFooter(p)
	p.v.retarget(p)
	p.move(1)
}

// addToBuffer puts the selected row in the file buffer, the rows marked,
// unless it is there already or cannot be.
func (p *panel) addToBuffer() {
	row, ok := p.selected()
	if !ok || p.marked(row) {
		return
	}
	if mark, ok := row.Mark(); ok {
		p.marks = append(p.marks, mark)
		p.v.list.InvalidateLayout()
		p.v.setBuffer(p)
		p.v.setFooter(p)
		p.v.retarget(p)
	}
}

// clearBuffer empties the file buffer after an action that kept the
// panel open.
func (p *panel) clearBuffer() {
	if len(p.marks) == 0 {
		return
	}
	p.marks = nil
	p.v.list.InvalidateLayout()
	p.v.setBuffer(p)
	p.v.setFooter(p)
	p.v.retarget(p)
}

// marked reports whether row is marked.
func (p *panel) marked(row search.Row) bool {
	return slices.ContainsFunc(p.marks, row.Marks)
}

// ballotOf is the ballot row shows, the session's own if it names one;
// "" while row is not marked.
func (p *panel) ballotOf(row search.Row) string {
	if !p.marked(row) {
		return ""
	}
	return markedBallot(p.sess.Options)
}

// nthItem is the row index of the n-th (1-based) item shown from the top
// of the list's view, -1 past the end.
func (p *panel) nthItem(n int) int {
	for i := p.v.list.firstShown(); i < len(p.frame.Rows); i++ {
		if p.frame.Rows[i].Header == "" {
			n--
			if n == 0 {
				return i
			}
		}
	}
	return -1
}

// rowPressed is a click on a row: select and accept; the right button
// opens its actions.
func (p *panel) rowPressed(i int, button uint32) {
	if i < 0 || i >= len(p.frame.Rows) || p.frame.Rows[i].Header != "" {
		return
	}
	p.setSelected(i)
	if button == evdev.BTNRight {
		p.showActions(p.frame.Rows[i])
		return
	}
	p.activate(0)
}

// rowRested says that the pointer came to r, or left it.
func (p *panel) rowRested(r *searchRow, on bool) {
	var of engine.Preview
	if r.index >= 0 && r.index < len(p.frame.Rows) && p.frame.Rows[r.index].Entry != nil {
		of = p.frame.Rows[r.index].Entry.Preview
	}
	p.v.people.rest(r, of, on)
}

// schedulePreview loads the selected row's preview once it rests, and
// drops one in flight for another row.
func (p *panel) schedulePreview() {
	row, ok := p.selected()
	id := ""
	var entry *search.Entry
	if ok {
		entry = row.Entry
	}
	if entry != nil && entry.Preview.Any() {
		id = entry.ID
	}
	// The same row again, as a frame for rows arriving late: whatever is
	// loading or loaded for it stands. A new entry with the same ID, as a
	// chat level replaced after a turn, streams again.
	if id != "" && id == p.previewFor && entry == p.previewEntry {
		return
	}
	ctx := p.preview.start(p.ctx)
	if id == "" {
		p.previewFor, p.previewEntry = "", nil
		p.v.showPreview(engine.PreviewContent{}, nil, entry)
		return
	}
	p.previewFor, p.previewEntry = id, entry
	preview := entry.Preview
	p.preview.settle(func() {
		p.preview.fetch(ctx, p.v.pane, preview, func(c engine.PreviewContent, err error) { p.v.showPreview(c, err, entry) })
	})
}

// finish ends the session: the outcome's effect, the CLI's answer, the
// engine stopped, and the exit played.
func (p *panel) finish(o search.Ending) {
	if p.closing {
		return
	}
	p.closing = true
	e := &panelEnding{s: p.s, frame: launcheripc.ServerFrame{Type: launcheripc.FrameResult, Filter: p.v.fieldText()}}
	o.End(e)
	p.afterClose = e.afterClose
	p.teardown()
	p.sess.Reply(e.frame)
}

// panelEnding is how a search session ends: the CLI's answer, and what
// runs once the panel has gone.
type panelEnding struct {
	s          *Surface
	frame      launcheripc.ServerFrame
	afterClose func()
}

// Close implements search.Ender.
func (*panelEnding) Close() {}

// Cancel implements search.Ender.
func (e *panelEnding) Cancel() {
	e.frame = launcheripc.Cancelled()
}

// CloseThen implements search.Ender.
func (e *panelEnding) CloseThen(run func()) {
	e.afterClose = func() { e.s.d.After(typeSettle, run) }
}

// Copy implements search.Ender.
func (e *panelEnding) Copy(text string) {
	e.s.copyPick(text)
	e.selected(text)
}

// Type implements search.Ender.
func (e *panelEnding) Type(t search.Type) {
	e.afterClose = func() { e.s.typeOnceClosed(t.Text, t.CaretBack) }
	e.selected(t.Text)
}

// Paste implements search.Ender.
func (e *panelEnding) Paste() { e.afterClose = e.s.pasteOnceClosed }

// selected answers the CLI with text.
func (e *panelEnding) selected(text string) {
	e.frame.Selected = []launcheripc.Selected{{Index: 0, Text: text}}
}

// release ends the session for a client that went away.
// dismiss ends the session cancelled.
func (p *panel) dismiss() { p.finish(search.Cancel{}) }

func (p *panel) session() *launcheripc.Session { return p.sess }

func (*panel) wants(o launcheripc.SessionOptions) bool { return wantsSearch(o) }

func (p *panel) release() {
	if p.closing {
		return
	}
	p.closing = true
	p.teardown()
	p.sess.Release()
}

func (p *panel) teardown() {
	if p.s.panel == p {
		p.s.panel = nil
	}
	p.preview.close()
	p.v.ql.close()
	p.v.people.close()
	p.cancel()
	if p.stopConfirm != nil {
		p.stopConfirm()
	}
	if p.eng != nil {
		p.eng.Stop()
	}
	if p.stopScale != nil {
		p.stopScale()
		p.stopScale = nil
	}
	if p.win == nil {
		p.v.release(p)
		return
	}
	win := p.win
	p.v.motion.close(p.s.d.Config().Animations, func() {
		win.Close()
		p.v.release(p)
		if p.afterClose != nil {
			p.afterClose()
		}
	})
}

// panelAction is what a panel key does.
type panelAction uint8

const (
	panelDown panelAction = iota + 1
	panelUp
	panelPageDown
	panelPageUp
	panelAccept
	panelAcceptSecond
	panelTab
	panelActions
	panelBack
	panelBackspace
	panelDelete
	panelNumber
	panelScope
	panelMark
	panelBufferAdd
	panelBufferAct
	panelLargeType
)

type panelKey struct {
	do panelAction
	n  int
}

// panelKeys is the panel's fixed key table. Plain digits and letters go
// to the field: they are what you search with.
var panelKeys = func() map[app.Accel]panelKey {
	table := map[string]panelKey{
		"Down": {do: panelDown}, "Control+n": {do: panelDown}, "Control+j": {do: panelDown},
		"Up": {do: panelUp}, "Control+p": {do: panelUp},
		"Page_Down": {do: panelPageDown}, "Page_Up": {do: panelPageUp},
		"Return": {do: panelAccept}, "KP_Enter": {do: panelAccept},
		"Control+Return":    {do: panelAcceptSecond},
		"Tab":               {do: panelTab},
		"Control+k":         {do: panelActions},
		"Escape":            {do: panelBack},
		"BackSpace":         {do: panelBackspace},
		"Control+BackSpace": {do: panelDelete},
		"Shift+Return":      {do: panelMark},
		"Alt+Up":            {do: panelBufferAdd},
		"Alt+Right":         {do: panelBufferAct},
		"Control+l":         {do: panelLargeType},
	}
	for _, accel := range contextMenuKeyNames {
		table[accel] = panelKey{do: panelActions}
	}
	for i := 1; i <= 9; i++ {
		table["Alt+"+strconv.Itoa(i)] = panelKey{do: panelNumber, n: i}
		table["Control+"+strconv.Itoa(i)] = panelKey{do: panelScope, n: i}
	}
	out := make(map[app.Accel]panelKey, len(table))
	for spec, k := range table {
		out[mustAccel(spec)] = k
	}
	return out
}()

// contextMenuKeyNames are the keys that open the selected row's
// actions, as they open a focused widget's context menu.
var contextMenuKeyNames = []string{"Menu", "Shift+F10"}

// contextMenuKeys are contextMenuKeyNames parsed.
var contextMenuKeys = func() []app.Accel {
	out := make([]app.Accel, len(contextMenuKeyNames))
	for i, spec := range contextMenuKeyNames {
		out[i] = mustAccel(spec)
	}
	return out
}()

// mustAccel parses one of the launcher's own key names.
func mustAccel(spec string) app.Accel {
	accel, err := app.ParseAccel(spec)
	if err != nil {
		panic("launcher: bad key " + spec + ": " + err.Error())
	}
	return accel
}

func lookupPanelKey(press app.Accel) (panelKey, bool) {
	k, ok := panelKeys[press]
	return k, ok
}

// hintFor is the footer's text: the default action, the second, how to
// open the actions, the key for Quick Look on a row it shows, marking
// or unmarking a row that can be marked, and how to leave.
func hintFor(p *panel, hints []launcherview.FooterHint) []launcherview.FooterHint {
	if p.frame.Chat != nil {
		return p.v.chat.hints(hints)
	}
	row, ok := p.selected()
	switch {
	case ok && len(p.actions) > 0:
		hints = append(hints, launcherview.FooterHint{Key: "Enter", Does: p.actions[0].Title})
		if len(p.actions) > 1 {
			hints = append(hints, launcherview.FooterHint{Key: "Ctrl+Enter", Does: p.actions[1].Title}, launcherview.FooterHint{Key: "Ctrl+K", Does: shelllocale.T("launcher-footer-actions")})
		}
		switch {
		case row.Entry.Completion != "":
			hints = append(hints, launcherview.FooterHint{Key: "Tab", Does: shelllocale.T("launcher-footer-complete")})
		case row.TakesQuery():
			hints = append(hints, launcherview.FooterHint{Key: "Tab", Does: shelllocale.T("launcher-footer-pass-query")})
		case p.frame.QuickAI && strings.TrimSpace(p.v.Entry.Text()) != "":
			hints = append(hints, launcherview.FooterHint{Key: "Tab", Does: shelllocale.T("launcher-footer-ask-ai")})
		}
		if len(p.quickLook) > 0 && (quickLookable(row.Entry.Preview) || p.v.people.whose(row.Entry.Preview) != nil) {
			hints = append(hints, launcherview.FooterHint{Key: p.quickLook[0].String(), Does: shelllocale.T("launcher-footer-quick-look")})
		}
		if _, ok := row.Mark(); ok {
			hints = append(hints, launcherview.FooterHint{Key: "Shift+Enter", Does: shelllocale.T(markHintKey(p.marked(row)))})
		}
		if row.Entry.LargeType != "" {
			hints = append(hints, launcherview.FooterHint{Key: "Ctrl+L", Does: shelllocale.T("launcher-footer-large-type")})
		}
	case !ok && p.frame.CanSubmit && p.frame.SubmitTitle != "":
		hints = append(hints, launcherview.FooterHint{Key: "Enter", Does: p.frame.SubmitTitle})
	}
	if len(p.marks) > 0 {
		hints = append(hints, launcherview.FooterHint{Key: "Alt+Right", Does: shelllocale.T("launcher-footer-buffer", i18n.Int("count", int64(len(p.marks))))})
	}
	if p.depth > 0 {
		return append(hints, launcherview.FooterHint{Key: "Esc", Does: shelllocale.T("launcher-footer-back")})
	}
	return append(hints, launcherview.CloseHint())
}

// markHintKey is the footer's words for Shift+Enter on a row marked or
// not.
func markHintKey(marked bool) string {
	if marked {
		return "launcher-footer-unmark"
	}
	return "launcher-footer-mark"
}

// appendHighlightMarkup appends a title in lys-ui markup to dst, the
// positions in grapheme clusters marked with open.
func appendHighlightMarkup(dst []byte, title string, positions []int, open string) []byte {
	if len(positions) == 0 {
		return launcherview.AppendEscaped(dst, title)
	}
	marked := false
	next := 0
	state := -1
	for i := 0; len(title) > 0; i++ {
		var cluster string
		cluster, title, _, state = uniseg.FirstGraphemeClusterInString(title, state)
		hit := next < len(positions) && positions[next] == i
		if hit {
			next++
		}
		if hit != marked {
			if hit {
				dst = append(dst, open...)
			} else {
				dst = append(dst, "</span>"...)
			}
			marked = hit
		}
		dst = launcherview.AppendEscaped(dst, cluster)
	}
	if marked {
		dst = append(dst, "</span>"...)
	}
	return dst
}
