package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/pause"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const pauseCallWait = pause.AuthTimeout + 10*time.Second

type pauseCandidate struct {
	unit        pause.Unit
	description string
}

type pauseListing struct {
	state      pause.State
	candidates []pauseCandidate
	err        error
}

type pauseControl interface {
	state(ctx context.Context) (pause.State, error)
	candidates(ctx context.Context) ([]pauseCandidate, error)
	pickSystem(ctx context.Context, names []string) error
	pickUser(ctx context.Context, names []string) error
	close() error
}

type busPausing struct {
	system, session *dbus.Conn
	client          *pause.Client
	uid             uint32
}

func openPausing(system, session func() (*dbus.Conn, error)) (pauseControl, error) {
	sys, err := system()
	if err != nil {
		return nil, fmt.Errorf("connect to the system bus: %w", err)
	}
	sess, err := session()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("connect to the session bus: %w", err), sys.Close())
	}
	return &busPausing{system: sys, session: sess, client: pause.NewClient(sys), uid: intconv.Must[uint32](os.Getuid())}, nil
}

func (b *busPausing) state(ctx context.Context) (pause.State, error) { return b.client.State(ctx) }

func (b *busPausing) candidates(ctx context.Context) ([]pauseCandidate, error) {
	system, err := listUnits(ctx, b.system)
	if err != nil {
		return nil, fmt.Errorf("list the system's units: %w", err)
	}
	user, err := listUnits(ctx, b.session)
	if err != nil {
		return nil, fmt.Errorf("list your units: %w", err)
	}
	return pausable(system, user, b.uid), nil
}

func (b *busPausing) pickSystem(ctx context.Context, names []string) error {
	return b.client.PickSystem(ctx, names)
}

func (b *busPausing) pickUser(ctx context.Context, names []string) error {
	return b.client.PickUser(ctx, names)
}

func (b *busPausing) close() error { return errors.Join(b.system.Close(), b.session.Close()) }

func listUnits(ctx context.Context, conn *dbus.Conn) ([]systemd1.ListedUnit, error) {
	var listed []systemd1.ListedUnit
	if err := conn.Object(systemd1.BusName, systemd1.Path).CallWithContext(ctx, systemd1.ManagerInterface+".ListUnits", 0).Store(&listed); err != nil {
		return nil, fmt.Errorf("ListUnits: %w", err)
	}
	return listed, nil
}

func pausable(system, user []systemd1.ListedUnit, uid uint32) []pauseCandidate {
	var out []pauseCandidate
	add := func(listed []systemd1.ListedUnit, unit func(string) (pause.Unit, error)) {
		for _, l := range listed {
			if l.Load != "loaded" {
				continue
			}
			if u, err := unit(l.Name); err == nil {
				out = append(out, pauseCandidate{unit: u, description: l.Description})
			}
		}
	}
	add(system, pause.System)
	add(user, func(name string) (pause.Unit, error) { return pause.User(uid, name) })
	slices.SortFunc(out, func(a, b pauseCandidate) int { return pause.Compare(a.unit, b.unit) })
	return slices.CompactFunc(out, func(a, b pauseCandidate) bool { return a.unit == b.unit })
}

func picksOf(st pause.State, scope pause.Scope, uid uint32) []string {
	var names []string
	for _, u := range st.Picks {
		if u.Scope() == scope && u.VisibleTo(uid) {
			names = append(names, u.Name())
		}
	}
	return names
}

func withPick(st pause.State, u pause.Unit, on bool) []string {
	names := slices.DeleteFunc(picksOf(st, u.Scope(), u.UID()), func(n string) bool { return n == u.Name() })
	if on {
		names = append(names, u.Name())
	}
	slices.Sort(names)
	return names
}

type pausing struct {
	onBox
	k       *kit
	uid     uint32
	listing pauseListing
	problem *inlineState
	rows    *widget.ItemGroup
	units   *widgets.KeptRows[pausedUnit, pausedUnit]
	state   *cardState
	add     *widget.Button
	addRow  *insetRow
}

func newPausing(k *kit) *pausing {
	s := &pausing{k: k, uid: intconv.Must[uint32](os.Getuid()), rows: widget.NewItemGroup(), state: k.cardState()}
	s.units = widgets.NewKeptRows(func(u pausedUnit) pausedUnit { return u }, s.row)
	body := gapBox(widget.Column)
	s.problem = k.inlineState()
	body.Append(s.problem.widget(), false)
	body.Append(s.rows, false)
	s.add = k.listAddButton("settings-power-pause-add", s.openPicker)
	s.addRow = newInsetAction(s.add)
	body.Append(s.addRow.widget(), false)
	s.root = rootBox{newSection(k, "settings-power-section-pause", body), owned{s}}
	s.load()
	return s
}

func (s *pausing) load() {
	async(s.k, func() pauseListing {
		ctl, err := s.k.pausing()
		if err != nil {
			return pauseListing{err: err}
		}
		listing := pauseListing{}
		listing.state, listing.err = callWithin(powerCallWait, ctl.state)
		if listing.err == nil {
			listing.candidates, listing.err = callWithin(powerCallWait, ctl.candidates)
		}
		listing.err = errors.Join(listing.err, ctl.close())
		return listing
	}, s.show)
}

func (s *pausing) fail(err error) {
	s.problem.Result(locale.T().Get("settings-power-pause-refused"), err)
}

func (s *pausing) show(l pauseListing) {
	t := locale.T()
	s.listing = l
	s.addRow.root.SetVisible(l.err == nil)
	if l.err != nil {
		s.state.Unavailable(symbolic.BatteryFull, t.Get("settings-power-pause-unavailable"), l.err)
		s.showUnits(nil)
		return
	}
	st := l.state.VisibleTo(s.uid)
	units := slices.Clone(st.Picks)
	for _, e := range st.Entries {
		units = append(units, e.Unit)
	}
	units = pause.Sorted(units)
	if len(units) == 0 {
		s.state.Empty(symbolic.BatteryFull, t.Get("settings-power-pause-none"))
	} else {
		s.state.Clear()
	}
	s.showUnits(units)
}

// pausedUnit is a unit with a row, and whether the user picked it.
type pausedUnit struct {
	unit   pause.Unit
	picked bool
}

func (s *pausing) showUnits(units []pause.Unit) {
	rows := make([]pausedUnit, len(units))
	for i, u := range units {
		rows[i] = pausedUnit{u, slices.Contains(s.listing.state.Picks, u)}
	}
	s.rows.SetItems(underState(s.state, s.units.Of(rows))...)
}

func scopeText(u pause.Unit) string {
	if u.Scope() == pause.ScopeSystem {
		return locale.T().Get("settings-power-pause-system")
	}
	return locale.T().Get("settings-power-pause-user")
}

// entryText is u's scope, and that it is paused while it is; failed
// is u's pause or resume that failed, over the error lys-power got,
// none while neither did.
func entryText(st pause.State, u pause.Unit) (text string, failed rowProblem) {
	t := locale.T()
	text = scopeText(u)
	i := slices.IndexFunc(st.Entries, func(e pause.Entry) bool { return e.Unit == u })
	if i < 0 {
		return text, rowProblem{}
	}
	e := st.Entries[i]
	switch e.Status {
	case pause.StatusPaused:
		return i18n.Detail(text, t.Get("settings-power-pause-paused")), rowProblem{}
	case pause.StatusPauseFailed:
		return text, rowProblem{summary: t.Get("settings-power-pause-failed"), err: errors.New(e.Err)}
	case pause.StatusResumeFailed:
		return text, rowProblem{summary: t.Get("settings-power-pause-resume-failed"), err: errors.New(e.Err)}
	}
	return text, rowProblem{}
}

// row is p's row, showing the listing's state.
func (s *pausing) row(p pausedUnit) widgets.KeptRow[pausedUnit] {
	u := p.unit
	name := u.Name()
	row := s.k.row("", "")
	row.AddClass("pause-unit")
	if p.picked {
		row.AddAction(s.k.removeButton("settings-power-pause-remove", func() {
			undone := name
			s.set(u, false)
			s.k.offerUndo(undone, func() { s.set(u, true) })
		}))
	}
	return widgets.KeptRow[pausedUnit]{Root: row, Show: func(pausedUnit) {
		name = u.Name()
		if i := slices.IndexFunc(s.listing.candidates, func(c pauseCandidate) bool { return c.unit == u }); i >= 0 {
			name = cmp.Or(s.listing.candidates[i].description, name)
		}
		text, failed := entryText(s.listing.state, u)
		row.SetTitle(name)
		row.SetDescription(i18n.Detail(u.Name(), text))
		row.showProblem(failed)
	}}
}

func (s *pausing) set(u pause.Unit, on bool) {
	names := withPick(s.listing.state, u, on)
	async(s.k, func() error {
		ctl, err := s.k.pausing()
		if err != nil {
			return err
		}
		err = doWithin(pauseCallWait, func(ctx context.Context) error {
			if u.Scope() == pause.ScopeSystem {
				return ctl.pickSystem(ctx, names)
			}
			return ctl.pickUser(ctx, names)
		})
		return errors.Join(err, ctl.close())
	}, func(err error) {
		s.fail(err)
		s.load()
	})
}

func (s *pausing) offered() []pauseCandidate {
	return slices.DeleteFunc(slices.Clone(s.listing.candidates), func(c pauseCandidate) bool {
		return slices.Contains(s.listing.state.Picks, c.unit)
	})
}

func (s *pausing) openPicker() {
	offered := s.offered()
	keys := make([]string, len(offered))
	byKey := make(map[string]pauseCandidate, len(offered))
	for i, c := range offered {
		keys[i] = c.unit.String()
		byKey[keys[i]] = c
	}
	text := func(key string) string {
		c := byKey[key]
		return i18n.Detail(cmp.Or(c.description, c.unit.Name()), c.unit.Name(), scopeText(c.unit))
	}
	openSearchPicker(s.k, s.add, keys, pickerSpec{
		class: "choice-popover", placeholder: "settings-power-pause-search", maxH: choiceListPx,
		row:  func(k *kit, key string) widget.Widget { return k.label(text(key)) },
		text: text,
	}, func(key string) { s.set(byKey[key].unit, true) })
}
