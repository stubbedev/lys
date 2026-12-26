package portal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/vardict"
)

// GlobalShortcutsIface bridges org.freedesktop.impl.portal.GlobalShortcuts
// to the compositor. Over lys-wm's xx_hotkey_v1 the user gives each
// shortcut its key in the shell's editor, starting from the app's
// preferred trigger, and the portal binds exactly that key. Over
// hyprland-global-shortcuts-v1, as xdg-desktop-portal-hyprland does,
// shortcuts the user allows are registered and the compositor owns the
// triggers: the user binds each in its config (Hyprland's `global`
// dispatcher). Either way presses come back as Activated / Deactivated.
// Without either protocol nothing can be bound.
const GlobalShortcutsIface = "org.freedesktop.impl.portal.GlobalShortcuts"

// shortcutBinding is how the portal binds, keeps, shows and lets the
// user configure shortcuts on the compositor's device: a configBinding
// or a hotkeyBinding.
type shortcutBinding interface {
	// bind binds the request's shortcuts, replying the response code and,
	// on success, each shortcut's trigger description.
	bind(g *globalShortcuts, r bindRequest) (uint32, func(id string) string)
	// keptTrigger is the trigger the store keeps for each of the owner's
	// shortcuts.
	keptTrigger(g *globalShortcuts, owner shortcutOwner, before []permissions.Shortcut) func(id string) string
	// shownTrigger is the trigger description replied for each of the
	// owner's shortcuts.
	shownTrigger(g *globalShortcuts, owner shortcutOwner, before []permissions.Shortcut) func(id string) string
	// keyEditor is the editor that gives the session's shortcuts their
	// keys, false where the user gives them in the compositor's config.
	keyEditor(g *globalShortcuts, caller portaldialogs.Caller, s *session, list []appShortcut) (func(), bool)
	// keysNote says where the shortcuts' keys are set.
	keysNote() string
}

// bindRequest is one BindShortcuts call: the session of owner binding
// shortcuts, the ones it bound before, and the dialogs the call asks
// through.
type bindRequest struct {
	dialogs   *portaldialogs.Client
	c         *call
	s         *session
	owner     shortcutOwner
	before    []permissions.Shortcut
	shortcuts []appShortcut
}

// configDevice registers shortcuts whose keys the compositor's config
// binds (waylandShortcuts, hyprland-global-shortcuts-v1).
type configDevice interface {
	// register binds s under key, the route its events carry; the
	// returned func unregisters it.
	register(key string, s deviceShortcut) (unregister func(), err error)
}

// deviceShortcut is a shortcut as a device binds it: the app's id for it,
// the app, what it does, and the app's preferred trigger as a hint.
type deviceShortcut struct {
	id, appID, description, trigger string
}

// shortcutEvents is what the device reports by route: each press and
// release, and the compositor withdrawing a binding.
type shortcutEvents struct {
	pressed func(key string, pressed bool)
	revoked func(key, message string)
}

// shortcut is one (sa{sv}): the id and its properties.
type shortcut struct {
	ID    string
	Props Vardict
}

// appShortcut is a shortcut as its app describes it; preferred is the
// trigger it would have, in the XDG shortcut syntax.
type appShortcut struct{ id, description, preferred string }

// sentShortcuts are the shortcuts owner sent, their mistyped properties
// logged and read as absent.
func sentShortcuts(owner string, sent []shortcut) []appShortcut {
	out := make([]appShortcut, len(sent))
	for i, s := range sent {
		props := readOptions("global shortcuts: "+s.ID, owner, s.Props)
		out[i] = appShortcut{id: s.ID, description: vardict.Value[string](props, "description"), preferred: vardict.Value[string](props, "preferred_trigger")}
	}
	return out
}

// shortcutState is a GlobalShortcuts session's shortcuts, once it bound
// some; it lives on the session, guarded by its mu.
type shortcutState struct {
	bound     bool
	shortcuts []appShortcut
}

// registration is one compositor registration of an app's shortcut,
// shared by every session of the app that bound it: the compositor
// refuses a second registration of the same app id and id.
type registration struct {
	id    string
	owner shortcutOwner
	// unregister releases it on the compositor, nil for a hotkey left
	// unassigned.
	unregister func()
	sessions   []dbus.ObjectPath
	// hotkey and trigger are a hotkeyDevice's binding and its
	// accelerator label, nil and "" while unassigned.
	hotkey  hotkey
	trigger string
}

// globalShortcuts is the interface: the compositor registrations, and
// the shortcuts each app bound before, kept across sessions; each
// session's binds live on its record.
type globalShortcuts struct {
	sessionRequests
	// start brings the device up on first use, reporting to events.
	start func(events shortcutEvents) (shortcutBinding, error)
	// now is the signals' millisecond clock (of an undefined base, as
	// the spec allows: monotonic since the portal started).
	now func() uint64
	// storePath keeps each app's bound shortcuts, "" without a state
	// directory.
	storePath string

	mu      sync.Mutex
	binding shortcutBinding
	regs    map[string]*registration

	life    context.Context
	end     context.CancelFunc
	pending int
	idle    *sync.Cond
}

// newGlobalShortcuts serves the interface, its signals stamped in
// milliseconds since it was built by clock.
func newGlobalShortcuts(sr sessionRequests, storePath string, start func(shortcutEvents) (shortcutBinding, error), clock func() time.Time) *globalShortcuts {
	started := clock()
	life, end := context.WithCancel(context.Background())
	g := &globalShortcuts{
		sessionRequests: sr, start: start, storePath: storePath,
		now:  func() uint64 { return intconv.Clamp[uint64](clock().Sub(started).Milliseconds()) },
		regs: map[string]*registration{},
		life: life, end: end,
	}
	g.idle = sync.NewCond(&g.mu)
	return g
}

var errShortcutsStopped = errors.New("global shortcuts: the portal is stopping")

func (g *globalShortcuts) background(fn func()) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.life.Err() != nil {
		return errShortcutsStopped
	}
	g.pending++
	go func() {
		defer g.finished()
		fn()
	}()
	return nil
}

func (g *globalShortcuts) finished() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pending--
	if g.pending == 0 {
		g.idle.Broadcast()
	}
}

func (g *globalShortcuts) waitIdle() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for g.pending > 0 {
		g.idle.Wait()
	}
}

func (g *globalShortcuts) close() {
	g.mu.Lock()
	g.end()
	g.mu.Unlock()
	g.waitIdle()
}

func (g *globalShortcuts) iface() dbusx.Interface {
	return dbusx.Interface{
		Name:       GlobalShortcutsIface,
		Methods:    globalShortcutsObject{g},
		Properties: dbusx.Getters{"version": func() any { return uint32(2) }},
		Signals:    []dbusx.SignalDecl{shortcutActivated, shortcutDeactivated, shortcutsChanged},
	}
}

// shortcutKey ties a compositor registration to its route; the unit
// separator keeps ("ab", "") apart from ("a", "b").
func shortcutKey(name, id string) string { return name + "\x1f" + id }

// shortcutOwner is whose shortcuts a session binds. An identified app
// owns them by its id: its sessions share the registrations and its
// later sessions find them allowed. A caller the frontend could not
// identify (app id "") has no identity to share or remember them under,
// so its session alone owns them, under a name of its own, and the user
// is asked each time.
type shortcutOwner struct {
	// appID is the app's id, "" for an unidentified caller.
	appID string
	// name is the app id the compositor registers the shortcuts under
	// and the user binds them by.
	name string
}

func ownerOf(s *session) shortcutOwner {
	if s.appID != "" {
		return shortcutOwner{appID: s.appID, name: s.appID}
	}
	parts := strings.Split(string(s.path), "/")
	return shortcutOwner{name: "unidentified-" + strings.Join(parts[max(len(parts)-2, 0):], "-")}
}

// identified reports an owner with an app id to remember shortcuts by.
func (o shortcutOwner) identified() bool { return o.appID != "" }

// device starts the device once.
func (g *globalShortcuts) device() (shortcutBinding, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.binding != nil {
		return g.binding, nil
	}
	binding, err := g.start(shortcutEvents{pressed: g.event, revoked: g.revoked})
	if err != nil {
		return nil, fmt.Errorf("no global shortcuts on this compositor: %w", err)
	}
	g.binding = binding
	return binding, nil
}

// event signals a press or release to every session that bound the
// shortcut.
func (g *globalShortcuts) event(key string, pressed bool) {
	stamp := g.now()
	g.mu.Lock()
	var id string
	var sessions []dbus.ObjectPath
	if reg, ok := g.regs[key]; ok {
		id, sessions = reg.id, slices.Clone(reg.sessions)
	}
	g.mu.Unlock()
	signal := shortcutDeactivated
	if pressed {
		signal = shortcutActivated
	}
	for _, s := range sessions {
		announce(g.conn, ObjectPath, signal, shortcutPress{Session: s, Shortcut: id, Timestamp: stamp, Options: Vardict{}})
	}
}

// register binds the shortcuts for the session: an owner's shortcut
// registered for another of its sessions is shared, any other is
// registered with the compositor.
func (g *globalShortcuts) register(dev configDevice, session dbus.ObjectPath, owner shortcutOwner, shortcuts []appShortcut) error {
	for _, s := range shortcuts {
		key := shortcutKey(owner.name, s.id)
		g.mu.Lock()
		reg, ok := g.regs[key]
		if ok && !slices.Contains(reg.sessions, session) {
			reg.sessions = append(reg.sessions, session)
		}
		g.mu.Unlock()
		if ok {
			continue
		}
		unregister, err := dev.register(key, deviceShortcut{
			id: s.id, appID: owner.name,
			description: s.description, trigger: s.preferred,
		})
		if err != nil {
			return fmt.Errorf("register %s: %w", s.id, err)
		}
		g.mu.Lock()
		g.regs[key] = &registration{id: s.id, owner: owner, unregister: unregister, sessions: []dbus.ObjectPath{session}}
		g.mu.Unlock()
	}
	return nil
}

// closeSession drops the session from its registrations, unregistering
// the ones no other session shares.
func (g *globalShortcuts) closeSession(session dbus.ObjectPath) {
	g.release(session, func(string) bool { return true })
}

// release drops the session from the registrations whose route only
// selects, unregistering the ones no other session shares.
func (g *globalShortcuts) release(session dbus.ObjectPath, only func(key string) bool) {
	g.mu.Lock()
	var stale []func()
	for key, reg := range g.regs {
		if !only(key) {
			continue
		}
		reg.sessions = slices.DeleteFunc(reg.sessions, func(s dbus.ObjectPath) bool { return s == session })
		if len(reg.sessions) == 0 {
			if reg.unregister != nil {
				stale = append(stale, reg.unregister)
			}
			delete(g.regs, key)
		}
	}
	g.mu.Unlock()
	for _, unregister := range stale {
		unregister()
	}
}

// loopEnded drops the device and its registrations, which died with
// the compositor connection, and closes every session bound on them.
func (g *globalShortcuts) loopEnded() {
	g.mu.Lock()
	g.binding = nil
	g.regs = map[string]*registration{}
	g.mu.Unlock()
	for _, s := range g.sessions.each(func(s *session) bool { return s.kind == kindGlobalShortcuts }) {
		g.sessions.close(s)
	}
}

// session is the live GlobalShortcuts session at path.
func (g *globalShortcuts) session(path dbus.ObjectPath) (*session, error) {
	s, ok := g.sessions.get(path)
	if !ok || s.kind != kindGlobalShortcuts {
		return nil, fmt.Errorf("no global-shortcuts session at %s", path)
	}
	return s, nil
}

// stored is the shortcuts each app bound before, by app id.
func (g *globalShortcuts) stored() (map[string][]permissions.Shortcut, error) {
	if g.storePath == "" {
		return map[string][]permissions.Shortcut{}, nil
	}
	return permissions.ReadShortcuts(g.storePath)
}

// remember keeps an identified owner's bound shortcuts, with their
// triggers, for its later sessions; an unidentified one's are not kept.
func (g *globalShortcuts) remember(owner shortcutOwner, kept []permissions.Shortcut) error {
	if !owner.identified() {
		return nil
	}
	if g.storePath == "" {
		return errors.New("no state directory to keep the shortcuts in")
	}
	return permissions.UpdateShortcuts(g.storePath, func(all map[string][]permissions.Shortcut) { all[owner.appID] = kept })
}

// boundBefore is an identified owner's shortcuts from earlier
// sessions, with the triggers they had; an unidentified one has none.
func (g *globalShortcuts) boundBefore(owner shortcutOwner) ([]permissions.Shortcut, error) {
	if !owner.identified() {
		return nil, nil
	}
	all, err := g.stored()
	if err != nil {
		return nil, err
	}
	return all[owner.appID], nil
}

// asShortcuts are stored shortcuts as an app's.
func asShortcuts(kept []permissions.Shortcut) []appShortcut {
	out := make([]appShortcut, len(kept))
	for i, s := range kept {
		out[i] = appShortcut{id: s.ID, description: s.Description}
	}
	return out
}

// keptAs are shortcuts as the store keeps them, each with the trigger
// triggerOf gives it.
func keptAs(shortcuts []appShortcut, triggerOf func(id string) string) []permissions.Shortcut {
	kept := make([]permissions.Shortcut, len(shortcuts))
	for i, s := range shortcuts {
		kept[i] = permissions.Shortcut{ID: s.id, Description: s.description, Trigger: triggerOf(s.id)}
	}
	return kept
}

// noTrigger is a configDevice's stored trigger: none, its keys live in
// the compositor's config.
func noTrigger(string) string { return "" }

// triggerDescription tells the user how the shortcut is triggered: by
// the bind they give it in the compositor's config, with Hyprland's
// `global` dispatcher.
func triggerDescription(name, id string) string {
	return i18n.Detail(shelllocale.T("portal-shortcuts-config-bind"), "global, "+name+":"+id)
}

// configTriggers describes how name's shortcuts are triggered over a
// configDevice: by the compositor's binds.
func configTriggers(name string) func(id string) string {
	return func(id string) string { return triggerDescription(name, id) }
}

// described are the shortcuts as the results carry them: the
// description and the trigger description triggerOf gives, never the
// app's preferred trigger.
func described(shortcuts []appShortcut, triggerOf func(id string) string) []shortcut {
	out := make([]shortcut, len(shortcuts))
	for i, s := range shortcuts {
		out[i] = shortcut{ID: s.id, Props: Vardict{
			"description":         dbus.MakeVariant(s.description),
			"trigger_description": dbus.MakeVariant(triggerOf(s.id)),
		}}
	}
	return out
}

// mergeShortcuts replaces the shortcuts of ids already present, in place,
// and appends the new ones, as xdph treats a re-bind as an update.
func mergeShortcuts(existing, incoming []appShortcut) []appShortcut {
	for _, in := range incoming {
		found := false
		for i := range existing {
			if existing[i].id == in.id {
				existing[i] = in
				found = true
				break
			}
		}
		if !found {
			existing = append(existing, in)
		}
	}
	return existing
}

// shortcutLines lists shortcuts for a dialog, one per line.
func shortcutLines(name string, shortcuts []appShortcut) string {
	lines := make([]string, len(shortcuts))
	for i, s := range shortcuts {
		lines[i] = shelllocale.T("portal-shortcuts-line", i18n.Str("shortcut", shownAs(s)), i18n.Str("keys", triggerDescription(name, s.id)))
	}
	return strings.Join(lines, "\n")
}

// unidentifiedNote tells the user an unidentified app's shortcuts last
// for this session only.
func unidentifiedNote() string { return "\n\n" + shelllocale.T("portal-shortcuts-unidentified") }

// consentBody lists the shortcuts to allow, noting when they will not
// be remembered.
func consentBody(owner shortcutOwner, shortcuts []appShortcut) string {
	body := shortcutLines(owner.name, shortcuts)
	if !owner.identified() {
		body += unidentifiedNote()
	}
	return body
}

// globalShortcutsObject carries the interface's D-Bus methods.
type globalShortcutsObject struct{ g *globalShortcuts }

// CreateSession opens a session; its shortcuts come with BindShortcuts.
func (o globalShortcutsObject) CreateSession(_, session dbus.ObjectPath, appID string, _ Vardict) (uint32, Vardict, *dbus.Error) {
	s, err := o.g.sessions.create(session, kindGlobalShortcuts, appID)
	if err != nil {
		warnf("global shortcuts: cannot mount session: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	s.mu.Lock()
	s.shortcuts = &shortcutState{}
	s.mu.Unlock()
	s.onClose(func() { o.g.closeSession(session) })
	return portalrequest.ResponseSuccess, Vardict{}, nil
}

// BindShortcuts registers the shortcuts with the compositor and replies
// the session's set. Over a hotkeyDevice the user gives the shortcuts
// the app did not bind before their keys (bindHotkeys); over a
// configDevice they are listed for the user to allow first, with how to
// give them keys. A compositor without either protocol fails the call.
func (o globalShortcutsObject) BindShortcuts(handle, session dbus.ObjectPath, sent []shortcut, parent string, _ Vardict) (uint32, Vardict, *dbus.Error) {
	s, err := o.g.session(session)
	if err != nil {
		warnf("global shortcuts: BindShortcuts: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	binding, err := o.g.device()
	if err != nil {
		warnf("global shortcuts: BindShortcuts: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	owner := ownerOf(s)
	shortcuts := sentShortcuts(owner.name, sent)
	before, err := o.g.boundBefore(owner)
	if err != nil {
		warnf("global shortcuts: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	dialogs := portaldialogs.NewClient(o.g.conn)
	c, ok := o.g.beginOnSession(handle, s, parent, dialogs.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	code, triggerOf := binding.bind(o.g, bindRequest{dialogs: dialogs, c: c, s: s, owner: owner, before: before, shortcuts: shortcuts})
	if code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	if s.closed() {
		o.g.closeSession(session)
		return portalrequest.ResponseCancelled, Vardict{}, nil
	}
	s.mu.Lock()
	s.shortcuts.bound = true
	s.shortcuts.shortcuts = mergeShortcuts(s.shortcuts.shortcuts, shortcuts)
	merged := slices.Clone(s.shortcuts.shortcuts)
	s.mu.Unlock()
	if err := o.g.remember(owner, keptAs(mergeShortcuts(asShortcuts(before), shortcuts), binding.keptTrigger(o.g, owner, before))); err != nil {
		warnf("global shortcuts: keeping %s's shortcuts: %v", owner.name, err)
	}
	return portalrequest.ResponseSuccess, Vardict{"shortcuts": dbus.MakeVariant(described(merged, triggerOf))}, nil
}

// configBinding binds on a configDevice: the user allows the
// shortcuts, and their keys are the compositor config's binds.
type configBinding struct{ dev configDevice }

// bind asks the user to allow the shortcuts the owner did not bind
// before and registers them all on the device.
func (b configBinding) bind(g *globalShortcuts, r bindRequest) (uint32, func(string) string) {
	fresh := slices.DeleteFunc(slices.Clone(r.shortcuts), func(sc appShortcut) bool {
		return slices.ContainsFunc(r.before, func(b permissions.Shortcut) bool { return b.ID == sc.id })
	})
	if len(fresh) > 0 {
		allowed, _, err := r.dialogs.Access(r.c.onShell(), r.c.caller, portaldialogs.AccessRequest{
			Title: shelllocale.T("portal-shortcuts-allow"), Subtitle: shelllocale.T("portal-shortcuts-in-background"),
			Body: consentBody(r.owner, fresh), GrantLabel: shelllocale.T("portal-allow"), DenyLabel: shelllocale.T("portal-deny"), Icon: shortcutsIcon,
		})
		if code := r.c.response("global shortcuts", allowed, err); code != portalrequest.ResponseSuccess {
			return code, nil
		}
	}
	if err := g.register(b.dev, r.s.path, r.owner, r.shortcuts); err != nil {
		warnf("global shortcuts: %v", err)
		return portalrequest.ResponseOther, nil
	}
	return portalrequest.ResponseSuccess, configTriggers(r.owner.name)
}

func (configBinding) keptTrigger(*globalShortcuts, shortcutOwner, []permissions.Shortcut) func(string) string {
	return noTrigger
}

func (configBinding) shownTrigger(_ *globalShortcuts, owner shortcutOwner, _ []permissions.Shortcut) func(string) string {
	return configTriggers(owner.name)
}

func (configBinding) keyEditor(*globalShortcuts, portaldialogs.Caller, *session, []appShortcut) (func(), bool) {
	return nil, false
}

func (configBinding) keysNote() string { return configKeysNote() }

// configKeysNote says the keys are the compositor config's binds.
func configKeysNote() string { return shelllocale.T("portal-shortcuts-config-keys") }

// ListShortcuts replies the session's shortcuts once it bound some,
// else the ones the app bound in earlier sessions; an unknown session
// fails.
func (o globalShortcutsObject) ListShortcuts(_, session dbus.ObjectPath) (uint32, Vardict, *dbus.Error) {
	s, err := o.g.session(session)
	if err != nil {
		warnf("global shortcuts: ListShortcuts: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	s.mu.Lock()
	bound, list := s.shortcuts.bound, slices.Clone(s.shortcuts.shortcuts)
	s.mu.Unlock()
	owner := ownerOf(s)
	var before []permissions.Shortcut
	if !bound {
		if before, err = o.g.boundBefore(owner); err != nil {
			warnf("global shortcuts: %v", err)
			return portalrequest.ResponseOther, Vardict{}, nil
		}
		list = asShortcuts(before)
	}
	triggerOf := configTriggers(owner.name)
	if binding, err := o.g.device(); err == nil {
		triggerOf = binding.shownTrigger(o.g, owner, before)
	}
	return portalrequest.ResponseSuccess, Vardict{"shortcuts": dbus.MakeVariant(described(list, triggerOf))}, nil
}

// ConfigureShortcuts lets the user change the session's shortcuts'
// keys: over a hotkeyDevice in the same editor a bind shows
// (configureHotkeys), else by showing how the compositor's binds give
// them keys. The dialog stays up on its own; the call returns at once.
func (o globalShortcutsObject) ConfigureShortcuts(session dbus.ObjectPath, parent string, _ Vardict) *dbus.Error {
	s, err := o.g.session(session)
	if err != nil {
		return dbusx.Failed(err.Error())
	}
	s.mu.Lock()
	list := slices.Clone(s.shortcuts.shortcuts)
	s.mu.Unlock()
	caller := portaldialogs.Caller{AppID: s.appID, ParentWindow: parent}
	subtitle := configKeysNote()
	if binding, err := o.g.device(); err == nil {
		if edit, ok := binding.keyEditor(o.g, caller, s, list); ok {
			if err := o.g.background(edit); err != nil {
				return dbusx.Failed(err.Error())
			}
			return nil
		}
		subtitle = binding.keysNote()
	}
	body := shelllocale.T("portal-shortcuts-none")
	if len(list) > 0 {
		body = shortcutLines(ownerOf(s).name, list)
	}
	if err := o.g.background(func() {
		ctx, cancel := context.WithTimeout(o.g.life, configureDialogTimeout)
		defer cancel()
		_, _, err := portaldialogs.NewClient(o.g.conn).Access(ctx, caller, portaldialogs.AccessRequest{
			Title: shelllocale.T("portal-shortcuts-title"), Subtitle: subtitle,
			Body: body, GrantLabel: shelllocale.T("portal-shortcuts-done"), DenyLabel: shelllocale.T("portal-shortcuts-close"), Icon: shortcutsIcon,
		})
		if err != nil {
			warnf("global shortcuts: configure dialog: %v", err)
		}
	}); err != nil {
		return dbusx.Failed(err.Error())
	}
	return nil
}

// configureDialogTimeout bounds how long the configure dialog's call
// waits on the user.
const configureDialogTimeout = 30 * time.Minute
