package bar

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/service/hyprland"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/appicons"
)

// The workspaces module on Hyprland: the filter
// with min-workspace-count placeholders and workspace rules, absolute
// or relative numbering, per-monitor active tracking with the
// active-on-other-monitor state, urgency tracked by window address
// from the event stream (whole-workspace or per-icon pulses), and the
// focus dispatch through hl.dsp.focus with the legacy fallback. The
// buttons render through the shared workspace widgets.

type hyprFiltered struct {
	id      int
	name    string
	windows int
}

type hyprFilter struct {
	showSpecial     bool
	monitorSpecific bool
	minCount        int
	activeID        int
	barMonitor      string
	ignore          []string
	rules           map[int]string
}

func hyprFilterWorkspaces(all []hyprland.Workspace, f hyprFilter) []hyprFiltered {
	maxID := f.minCount
	out := make([]hyprFiltered, 0, len(all))
	for _, ws := range all {
		if barview.HyprlandIgnored(ws.ID, f.ignore) {
			continue
		}
		if ws.ID < 0 && !f.showSpecial {
			continue
		}
		if f.minCount > 0 && ws.ID > 0 && ws.ID > maxID && ws.ID != f.activeID && ws.Windows == 0 {
			continue
		}
		if f.monitorSpecific && f.barMonitor != "" && ws.Monitor != f.barMonitor {
			continue
		}
		out = append(out, hyprFiltered{id: ws.ID, name: ws.Name, windows: ws.Windows})
	}
	if f.minCount > 0 {
		out = hyprAddPlaceholders(out, all, f, maxID)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

// hyprAddPlaceholders is empty buttons for
// the ids up to the count this bar should own, and one for an active
// workspace Hyprland has not created yet.
func hyprAddPlaceholders(out []hyprFiltered, all []hyprland.Workspace, f hyprFilter, maxID int) []hyprFiltered {
	existing := map[int]bool{}
	for _, ws := range out {
		existing[ws.id] = true
	}
	for _, ws := range all {
		if ws.ID > 0 && ws.ID <= maxID {
			existing[ws.ID] = true
		}
	}
	for id := 1; id <= maxID; id++ {
		if existing[id] || barview.HyprlandIgnored(id, f.ignore) {
			continue
		}
		if f.monitorSpecific {
			if f.barMonitor == "" {
				continue
			}
			if rule, ok := f.rules[id]; !ok || rule != f.barMonitor {
				continue
			}
		}
		out = append(out, hyprFiltered{id: id})
		existing[id] = true
	}
	if f.activeID > 0 && !existing[f.activeID] && !barview.HyprlandIgnored(f.activeID, f.ignore) && hyprIncludeActivePlaceholder(all, f) {
		out = append(out, hyprFiltered{id: f.activeID})
	}
	return out
}

func hyprIncludeActivePlaceholder(all []hyprland.Workspace, f hyprFilter) bool {
	if !f.monitorSpecific || f.barMonitor == "" {
		return true
	}
	monitor, found := "", false
	for _, ws := range all {
		if ws.ID == f.activeID {
			monitor, found = ws.Monitor, true
			break
		}
	}
	if !found {
		monitor, found = f.rules[f.activeID]
	}
	return !found || monitor == f.barMonitor
}

func hyprState(active, activeAnyMonitor bool, windows int) string {
	switch {
	case active:
		return "active"
	case activeAnyMonitor:
		return "active-other-monitor"
	case windows > 0:
		return "occupied"
	}
	return "empty"
}

func hyprNavigate(current, direction, total int) int {
	switch {
	case direction > 0:
		return (current + 1) % total
	case current == 0:
		return total - 1
	}
	return current - 1
}

// hyprWindows is Hyprland's clients and the addresses of the urgent
// ones.
type hyprWindows struct {
	clients []hyprland.Client
	urgent  map[string]bool
}

// workspaceIcons is one icon per client on workspace id, or per
// case-folded class under dedupe (the first client of a class picks the
// icon).
func (w hyprWindows) workspaceIcons(id int, cfg config.CompositorWorkspacesConfig, icons *appicons.Resolver) []barview.WorkspaceAppIcon {
	var out []barview.WorkspaceAppIcon
	seen := map[string]int{}
	urgent := w.urgent
	for i, c := range w.clients {
		if c.Workspace.ID != id {
			continue
		}
		key := strings.ToLower(c.Class)
		if cfg.AppIconsDedupe {
			if idx, ok := seen[key]; ok {
				out[idx].WindowIDs = append(out[idx].WindowIDs, uint64(i))
				out[idx].Urgent = out[idx].Urgent || urgent[c.Address]
				continue
			}
			seen[key] = len(out)
		}
		out = append(out, barview.WorkspaceAppIcon{
			Name:      icons.Resolve(hyprAppWindow(c)),
			WindowIDs: []uint64{uint64(i)},
			Urgent:    urgent[c.Address],
		})
	}
	return out
}

func hyprAppWindow(c hyprland.Client) appicons.Window {
	return appicons.Window{AppID: c.Class, HasAppID: c.Class != "", Title: c.Title, HasTitle: c.Title != ""}
}

// hyprSync is the pass an event leaves due: none, the buttons over the
// current filter, or the filter and then the buttons.
type hyprSync uint8

const (
	hyprSyncNone hyprSync = iota
	hyprSyncRender
	hyprSyncRebuild
)

// hyprlandWorkspaces is the component's state over a cached compositor
// snapshot.
type hyprlandWorkspaces struct {
	cwsView
	hcfg config.WorkspacesConfig
	conn *hyprland.Connection

	workspaces []hyprland.Workspace
	monitors   []hyprland.Monitor
	clients    []hyprland.Client

	activeID       int
	activeAny      map[int]bool
	focusedMonitor string
	rules          map[int]string
	urgent         map[string]bool
	reads          *offLoopRead[hyprSnapshot]
	pending        []hyprland.Event
	rulesDue       atomic.Bool
	firstDue       atomic.Bool
	anyUrgent      atomic.Bool
	firstRead

	filtered []hyprFiltered
	models   []barview.WorkspaceButton
}

func newHyprlandWorkspaces(ctx ModuleContext) (Module, error) {
	if ctx.Hyprland == nil {
		return nil, errors.New("workspaces: no Hyprland connection")
	}
	hcfg := ctx.Config.Workspaces
	m := &hyprlandWorkspaces{
		ctx: ctx, cfg: hcfg.View(compositor.Hyprland), flavor: barview.FlavorHyprland, otherMonitor: &hcfg.ActiveOnOtherMonitorColor,
		hcfg:   hcfg,
		conn:   ctx.Hyprland,
		urgent: map[string]bool{},
		rules:  map[int]string{},
	}
	m.actions = cwsActions{
		focus:    func(ws barview.Workspace) cwsAction { return m.switchTo(ws.Num) },
		next:     func() cwsAction { return m.navigate(1) },
		previous: func() cwsAction { return m.navigate(-1) },
		last: func() cwsAction {
			return func(context.Context) error { return m.conn.Dispatch(hyprland.FocusPreviousWorkspace()) }
		},
	}
	newCwsRow(&m.cwsView, m.workspaceWindows)
	m.hideUntilRead(m.strip.Segments())
	m.firstDue.Store(true)
	m.rulesDue.Store(true)
	m.reads = newOffLoopRead(ctx, "workspaces", m.read, m.apply)
	if ctx.App == nil {
		m.reads.first()
		return m, nil
	}
	go func() {
		events, err := ctx.Hyprland.Events(ctx.Life())
		if err != nil {
			log.Printf("workspaces: Hyprland events: %v", err)
			m.reads.first()
			return
		}
		m.reads.first()
		pumpHyprEvents(events, m.worthPosting, m.ctx.Invoke, m.enqueue)
	}()
	return m, nil
}

// pumpHyprEvents hands the events worth a read to deliver on the loop: one
// call waits on the loop at a time, with every event since the last.
func pumpHyprEvents(events <-chan hyprland.Event, worth func(hyprland.Event) bool, onLoop func(func()), deliver func(hyprland.Event)) {
	batches := feed.NewGather(onLoop, []hyprland.Event(nil), []hyprland.Event(nil),
		func(batch *[]hyprland.Event, ev hyprland.Event) { *batch = append(*batch, ev) },
		func(batch *[]hyprland.Event) {
			for _, ev := range *batch {
				deliver(ev)
			}
			clear(*batch)
			*batch = (*batch)[:0]
		})
	for ev := range events {
		if worth(ev) {
			batches.Give(ev)
		}
	}
}

type hyprSnapshot struct {
	workspaces []hyprland.Workspace
	monitors   []hyprland.Monitor
	clients    []hyprland.Client
	rules      map[int]string
	first      bool
	active     int
	activeOK   bool
}

func (m *hyprlandWorkspaces) read(context.Context) (hyprSnapshot, error) {
	var s hyprSnapshot
	var err error
	if s.workspaces, err = m.conn.Workspaces(); err != nil {
		return s, err
	}
	if s.monitors, err = m.conn.Monitors(); err != nil {
		return s, err
	}
	if s.clients, err = m.conn.Clients(); err != nil {
		return s, err
	}
	if m.rulesDue.Swap(false) {
		s.rules = m.readRules()
	}
	if m.firstDue.Swap(false) {
		s.first = true
		if ws, err := m.conn.ActiveWorkspace(); err == nil {
			s.active, s.activeOK = ws.ID, true
		}
	}
	return s, nil
}

func (m *hyprlandWorkspaces) take(s hyprSnapshot) {
	m.workspaces, m.monitors, m.clients = s.workspaces, s.monitors, s.clients
	if s.rules != nil {
		m.rules = s.rules
	}
}

func (m *hyprlandWorkspaces) enqueue(ev hyprland.Event) {
	if !m.relevant(ev) {
		return
	}
	if ev.Kind == hyprland.EventConfigReloaded {
		m.rulesDue.Store(true)
	}
	m.pending = append(m.pending, ev)
	m.reads.request()
}

func (m *hyprlandWorkspaces) apply(s hyprSnapshot) {
	m.take(s)
	if s.first {
		m.initActive(s.active, s.activeOK)
	}
	m.reveal()
	defer func() { m.anyUrgent.Store(len(m.urgent) > 0) }()
	events := m.pending
	m.pending = nil
	if len(events) == 0 {
		m.rebuild()
		return
	}
	due := hyprSyncNone
	for _, ev := range events {
		due = max(due, m.handle(ev))
	}
	m.sync(due)
}

func (m *hyprlandWorkspaces) sync(due hyprSync) {
	switch due {
	case hyprSyncRebuild:
		m.rebuild()
	case hyprSyncRender:
		m.render()
	case hyprSyncNone:
	}
}

// readRules: positive numeric rules
// bound to a monitor; a failed load leaves no rules.
func (m *hyprlandWorkspaces) readRules() map[int]string {
	out := map[int]string{}
	rules, err := m.conn.WorkspaceRules()
	if err != nil {
		log.Printf("workspaces: cannot load Hyprland workspace rules: %v", err)
		return out
	}
	for _, rule := range rules {
		id, err := strconv.Atoi(rule.WorkspaceString)
		if err != nil || id <= 0 || rule.Monitor == nil {
			continue
		}
		out[id] = *rule.Monitor
	}
	return out
}

// trackActive reports whether the bar's own monitor decides the active
// workspace (monitor-specific or the other-monitor highlight).
func (m *hyprlandWorkspaces) trackActive() bool {
	return m.cfg.MonitorSpecific || m.hcfg.HighlightActiveOnOtherMonitor
}

// initActive sets the initial active workspace, the other-monitor set,
// and the focused monitor.
func (m *hyprlandWorkspaces) initActive(active int, activeOK bool) {
	m.activeID = 1
	m.activeAny = map[int]bool{}
	found := false
	for _, mon := range m.monitors {
		m.activeAny[mon.ActiveWS.ID] = true
		if mon.Focused {
			m.focusedMonitor = mon.Name
		}
		if m.trackActive() && m.ctx.Connector != "" && mon.Name == m.ctx.Connector {
			m.activeID, found = mon.ActiveWS.ID, true
		}
	}
	if !found && activeOK {
		m.activeID = active
	}
}

func (m *hyprlandWorkspaces) refreshActive() {
	m.activeAny = map[int]bool{}
	for _, mon := range m.monitors {
		m.activeAny[mon.ActiveWS.ID] = true
	}
	if m.trackActive() && m.ctx.Connector != "" {
		for _, mon := range m.monitors {
			if mon.Name == m.ctx.Connector {
				m.activeID = mon.ActiveWS.ID
				return
			}
		}
	}
	for _, mon := range m.monitors {
		if mon.Focused {
			m.activeID = mon.ActiveWS.ID
			return
		}
	}
}

func (m *hyprlandWorkspaces) filter() hyprFilter {
	return hyprFilter{
		showSpecial:     m.hcfg.ShowSpecial,
		monitorSpecific: m.cfg.MonitorSpecific,
		minCount:        int(m.hcfg.MinWorkspaceCount),
		activeID:        m.activeID,
		barMonitor:      m.ctx.Connector,
		ignore:          m.cfg.WorkspaceIgnore,
		rules:           m.rules,
	}
}

func (m *hyprlandWorkspaces) rebuild() {
	m.refreshActive()
	m.filtered = hyprFilterWorkspaces(m.workspaces, m.filter())
	m.render()
}

// render is the button pass shared by a rebuild and an active change:
// states and urgency over the current filter.
func (m *hyprlandWorkspaces) render() {
	numbering := barview.NewHyprNumbering(m.hcfg, m.ctx.Connector, m.rules)
	perIcon := m.cfg.AppIconsShow && m.cfg.UrgentMode == config.UrgentApplication
	windows := map[int]int{}
	for _, ws := range m.workspaces {
		windows[ws.ID] = ws.Windows
	}
	m.models = make([]barview.WorkspaceButton, 0, len(m.filtered))
	for _, ws := range m.filtered {
		isUrgent := m.cfg.UrgentShow && m.hasUrgentWindow(ws.id)
		var urgentAddrs map[string]bool
		if isUrgent && perIcon {
			urgentAddrs = m.urgent
		}
		model := barview.WorkspaceButton{
			Flavor: barview.FlavorHyprland,
			WS: barview.Workspace{
				ID: uint64(ws.id), Num: ws.id, Name: ws.name, HasName: ws.name != "",
				Active: ws.id == m.activeID, HasWindows: windows[ws.id] > 0,
			},
		}
		if style, styled := m.cfg.WorkspaceMap[strconv.Itoa(ws.id)]; styled && style.Icon != nil {
			model.Icon = *style.Icon
		}
		model.Label, model.HasLabel = numbering.Label(ws.id, ws.name), true
		if m.cfg.AppIconsShow {
			model.AppIcons = hyprWindows{clients: m.clients, urgent: urgentAddrs}.workspaceIcons(ws.id, m.cfg, m.icons)
		}
		// With urgent addresses and icons to carry them
		// the icons pulse and the button does not; otherwise the button
		// takes the workspace's urgency (the icons were resolved without
		// addresses, so none of them is marked).
		model.Urgent = isUrgent && (len(urgentAddrs) == 0 || len(model.AppIcons) == 0)
		model.Classes = m.classes(ws.id, hyprState(model.WS.Active, m.activeAny[ws.id], windows[ws.id]), model.Urgent)
		m.models = append(m.models, model)
	}
	m.strip.Set(m.models)
}

func (m *hyprlandWorkspaces) classes(id int, state string, urgent bool) []string {
	classes := []string{"workspace", m.cfg.ActiveIndicator.CSSClass()}
	if id < 0 {
		classes = append(classes, "special")
	}
	if m.strip.Orientation() == widget.Vertical {
		classes = append(classes, "vertical")
	}
	classes = append(classes, barview.HyprIDClass(id), state)
	if urgent {
		classes = append(classes, "urgent")
	}
	return classes
}

func (m *hyprlandWorkspaces) hasUrgentWindow(id int) bool {
	if len(m.urgent) == 0 {
		return false
	}
	for _, c := range m.clients {
		if c.Workspace.ID == id && m.urgent[c.Address] {
			return true
		}
	}
	return false
}

func (m *hyprlandWorkspaces) clearUrgentFor(id int) {
	for _, c := range m.clients {
		if c.Workspace.ID == id {
			delete(m.urgent, c.Address)
		}
	}
}

func (m *hyprlandWorkspaces) pruneUrgent() {
	live := map[string]bool{}
	for _, c := range m.clients {
		live[c.Address] = true
	}
	for address := range m.urgent {
		if !live[address] {
			delete(m.urgent, address)
		}
	}
}

// syncBlink pulses the strip exactly while a window is urgent.
func (m *hyprlandWorkspaces) syncBlink() {
	m.blink.set(m.cfg.UrgentShow && len(m.urgent) > 0)
}

func (m *hyprlandWorkspaces) workspaceMonitor(id int) (string, bool) {
	for _, ws := range m.workspaces {
		if ws.ID == id {
			return ws.Monitor, true
		}
	}
	monitor, ok := m.rules[id]
	return monitor, ok
}

func (m *hyprlandWorkspaces) applyWorkspaceEvent() bool {
	if m.ctx.Connector == "" {
		return true
	}
	if m.focusedMonitor != "" {
		return m.focusedMonitor == m.ctx.Connector
	}
	for _, mon := range m.monitors {
		if mon.Focused {
			return mon.Name == m.ctx.Connector
		}
	}
	return true
}

func (m *hyprlandWorkspaces) applyActiveChange(id int, tracked bool) bool {
	if !tracked {
		return true
	}
	if m.ctx.Connector == "" {
		return m.applyWorkspaceEvent()
	}
	if monitor, ok := m.workspaceMonitor(id); ok {
		return monitor == m.ctx.Connector
	}
	return m.applyWorkspaceEvent()
}

// syncAfterActiveChange is the pass an active change needs: a
// placeholder set may change with the active id, so min-workspace-count
// re-filters; otherwise only the states move.
func (m *hyprlandWorkspaces) syncAfterActiveChange() hyprSync {
	if int(m.hcfg.MinWorkspaceCount) > 0 {
		return hyprSyncRebuild
	}
	return hyprSyncRender
}

// relevant reports whether an event needs handling, so the frequent
// ones it ignores (titles without title: patterns, focus of a window
// that was never urgent, everything unwatched) cost no query.
func (m *hyprlandWorkspaces) relevant(ev hyprland.Event) bool {
	e, ok := hyprEvents[ev.Kind]
	return ok && e.relevant(m, ev)
}

// worthPosting filters off the loop, where the urgent windows cannot be
// read: an active window counts while any window may be urgent, the loop's
// relevant deciding for the one it names.
func (m *hyprlandWorkspaces) worthPosting(ev hyprland.Event) bool {
	e, ok := hyprEvents[ev.Kind]
	return ok && e.posted(m)
}

// handle applies a watched event to the state, on a fresh snapshot, and
// says which pass it leaves due.
func (m *hyprlandWorkspaces) handle(ev hyprland.Event) hyprSync {
	e, ok := hyprEvents[ev.Kind]
	if !ok {
		return hyprSyncNone
	}
	return e.handle(m, ev)
}

// hyprEvent is how the workspaces follow an event kind: whether one is
// posted to the loop, read off it; whether it is relevant there; and what
// it does to the state, saying which pass it leaves due.
type hyprEvent struct {
	posted   func(m *hyprlandWorkspaces) bool
	relevant func(m *hyprlandWorkspaces, ev hyprland.Event) bool
	handle   func(m *hyprlandWorkspaces, ev hyprland.Event) hyprSync
}

// hyprWatched is an event kind always followed.
func hyprWatched(handle func(m *hyprlandWorkspaces, ev hyprland.Event) hyprSync) hyprEvent {
	return hyprEvent{
		posted:   func(*hyprlandWorkspaces) bool { return true },
		relevant: func(*hyprlandWorkspaces, hyprland.Event) bool { return true },
		handle:   handle,
	}
}

// hyprEvents is every event kind the workspaces follow; the rest are
// dropped off the loop.
var hyprEvents = map[hyprland.EventKind]hyprEvent{
	hyprland.EventWorkspaceV2:      hyprWatched((*hyprlandWorkspaces).workspaceActivated),
	hyprland.EventFocusedMonV2:     hyprWatched((*hyprlandWorkspaces).monitorFocused),
	hyprland.EventCreateWspcV2:     hyprWatched(hyprRebuild),
	hyprland.EventDestroyWspcV2:    hyprWatched(hyprRebuild),
	hyprland.EventMoveWorkspaceV2:  hyprWatched(hyprRebuild),
	hyprland.EventRenameWorkspace:  hyprWatched(hyprRebuild),
	hyprland.EventActiveSpecialV2:  hyprWatched(hyprRebuild),
	hyprland.EventMonitorAddedV2:   hyprWatched(hyprRebuild),
	hyprland.EventMonitorRemovedV2: hyprWatched(hyprRebuild),
	hyprland.EventConfigReloaded:   hyprWatched(hyprRebuild),
	hyprland.EventOpenWindow:       hyprWatched((*hyprlandWorkspaces).windowsChanged),
	hyprland.EventCloseWindow:      hyprWatched((*hyprlandWorkspaces).windowsChanged),
	hyprland.EventMoveWindow:       hyprWatched((*hyprlandWorkspaces).windowsChanged),
	hyprland.EventMoveWindowV2:     hyprWatched((*hyprlandWorkspaces).windowsChanged),
	hyprland.EventWindowTitleV2: {
		posted:   func(m *hyprlandWorkspaces) bool { return cwsFollowsTitles(m.cfg) },
		relevant: func(m *hyprlandWorkspaces, _ hyprland.Event) bool { return cwsFollowsTitles(m.cfg) },
		handle:   hyprRebuild,
	},
	hyprland.EventUrgent: {
		posted:   (*hyprlandWorkspaces).mayBeUrgent,
		relevant: func(m *hyprlandWorkspaces, _ hyprland.Event) bool { return m.mayBeUrgent() },
		handle:   (*hyprlandWorkspaces).windowUrgent,
	},
	hyprland.EventActiveWindowV2: {
		posted:   func(m *hyprlandWorkspaces) bool { return m.anyUrgent.Load() },
		relevant: func(m *hyprlandWorkspaces, ev hyprland.Event) bool { return m.urgent[ev.Address] },
		handle:   (*hyprlandWorkspaces).windowActivated,
	},
}

func hyprRebuild(*hyprlandWorkspaces, hyprland.Event) hyprSync { return hyprSyncRebuild }

// mayBeUrgent notes, off the loop, that a window may be urgent: active
// windows count from then on.
func (m *hyprlandWorkspaces) mayBeUrgent() bool {
	m.anyUrgent.Store(true)
	return true
}

func (m *hyprlandWorkspaces) workspaceActivated(ev hyprland.Event) hyprSync {
	if !m.applyActiveChange(ev.ID, m.trackActive()) {
		if !m.cfg.MonitorSpecific && m.hcfg.HighlightActiveOnOtherMonitor {
			return hyprSyncRebuild
		}
		return hyprSyncNone
	}
	m.clearUrgentFor(ev.ID)
	m.syncBlink()
	delete(m.activeAny, m.activeID)
	m.activeAny[ev.ID] = true
	m.activeID = ev.ID
	return m.syncAfterActiveChange()
}

func (m *hyprlandWorkspaces) monitorFocused(ev hyprland.Event) hyprSync {
	m.focusedMonitor = ev.Name
	if m.trackActive() && m.ctx.Connector != "" && m.ctx.Connector != ev.Name {
		return hyprSyncNone
	}
	m.clearUrgentFor(ev.ID)
	m.syncBlink()
	m.activeID = ev.ID
	return m.syncAfterActiveChange()
}

func (m *hyprlandWorkspaces) windowsChanged(hyprland.Event) hyprSync {
	m.pruneUrgent()
	m.syncBlink()
	return hyprSyncRebuild
}

func (m *hyprlandWorkspaces) windowUrgent(ev hyprland.Event) hyprSync {
	m.urgent[ev.Address] = true
	m.syncBlink()
	return hyprSyncRender
}

func (m *hyprlandWorkspaces) windowActivated(ev hyprland.Event) hyprSync {
	delete(m.urgent, ev.Address)
	m.syncBlink()
	return hyprSyncRender
}

func (m *hyprlandWorkspaces) switchAction(id int) (hyprland.Action, error) {
	if id >= 0 {
		return hyprland.FocusWorkspace(id), nil
	}
	for _, ws := range m.workspaces {
		if ws.ID == id && ws.Name != "" {
			return hyprland.FocusNamedWorkspace(ws.Name), nil
		}
	}
	return hyprland.Action{}, fmt.Errorf("workspace %d: no resolvable selector, skipping dispatch", id)
}

// switchTo resolves the workspace on the loop; what it returns dispatches off it.
func (m *hyprlandWorkspaces) switchTo(id int) cwsAction {
	action, err := m.switchAction(id)
	return func(context.Context) error {
		if err != nil {
			return err
		}
		if err := m.conn.Dispatch(action); err != nil {
			return fmt.Errorf("cannot switch workspace %d: %w", id, err)
		}
		return nil
	}
}

// navigate picks the next or previous displayed workspace, wrapping.
func (m *hyprlandWorkspaces) navigate(direction int) cwsAction {
	list := hyprFilterWorkspaces(m.workspaces, m.filter())
	if len(list) == 0 {
		return func(context.Context) error { return nil }
	}
	current := 0
	for i, ws := range list {
		if ws.id == m.activeID {
			current = i
			break
		}
	}
	return m.switchTo(list[hyprNavigate(current, direction, len(list))].id)
}

func (m *hyprlandWorkspaces) Root() widget.Widget { return m.strip.Segments() }

func (m *hyprlandWorkspaces) ownsChrome() {}

// Stop releases the pulse.
func (m *hyprlandWorkspaces) Stop() { m.blink.close() }

// workspaceWindows is what a workspace preview shows: the workspace's
// mapped windows where Hyprland places them.
func (m *hyprlandWorkspaces) workspaceWindows(ws barview.Workspace) []previewWindow {
	var out []previewWindow
	for _, c := range m.clients {
		if c.Workspace.ID != ws.Num || !c.Mapped || c.Hidden {
			continue
		}
		out = append(out, previewWindow{
			id: c.Address, title: c.Title, appID: c.Class,
			rect: wmipc.Rect{X: c.At[0], Y: c.At[1], Width: c.Size[0], Height: c.Size[1]}, hasRect: true,
		})
	}
	return out
}
