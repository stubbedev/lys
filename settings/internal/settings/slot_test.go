package settings

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/ui/widget"
)

// memoryPlace is stored as a place, refusing what refuse holds for.
func memoryPlace(stored *any, refuse func(v any) bool) valuePlace {
	return partPlace{
		read: func() (any, error) { return *stored, nil },
		write: func(v any) error {
			if refuse != nil && refuse(v) {
				return errors.New("refused")
			}
			*stored = v
			return nil
		},
		drop: func() error { *stored = nil; return nil },
		say:  func(error) {},
	}
}

// placeHolding is a place of its own holding v.
func placeHolding(v any) valuePlace { return memoryPlace(&v, nil) }

func TestASlotTellsAbsentFromMistypedFromZero(t *testing.T) {
	for _, tc := range []struct {
		name string
		held any
		set  bool
		err  string
	}{
		{name: "unset"},
		{name: "zero", held: "", set: true},
		{name: "a value", held: "x", set: true},
		{name: "mistyped", held: 3, err: "a int, not a string"},
	} {
		var said error
		at := partPlace{valuePlace: placeHolding(tc.held), say: func(err error) { said = err }}
		s := slotOf[string](at)
		v, set, err := s.lookup()
		if want, _ := tc.held.(string); v != want || set != tc.set || errText(err) != tc.err {
			t.Errorf("%s: %q, set %v, %v; want %q, set %v, %q", tc.name, v, set, err, want, tc.set, tc.err)
		}
		if v, shown := s.held(); v != "" && !shown || shown != tc.set || errText(said) != tc.err {
			t.Errorf("%s: shows %q (%v) and says %v, want %q", tc.name, v, shown, said, tc.err)
		}
	}
}

func TestDecodingTakesNoValueForAnother(t *testing.T) {
	type decoded struct {
		v   any
		err string
	}
	of := func(v any, err error) decoded { return decoded{v, errText(err)} }
	size := func(v any) decoded { return of(decodeAs[config.Size](v)) }
	for name, tc := range map[string]struct{ got, want decoded }{
		"a whole number as a float": {of(decodeAs[float64](4)), decoded{v: 4.0}},
		"a text as a float":         {of(decodeAs[float64]("4")), decoded{v: 0.0, err: "a string, not a float64"}},
		"a decoder's int":           {of(decodeAs[int64](4)), decoded{v: int64(4)}},
		"a fraction as an integer":  {of(decodeAs[int64](4.5)), decoded{v: int64(0), err: "a float64, not a int64"}},
		"words":                     {of(decodeAs[[]string]([]any{"a", "b"})), decoded{v: []string{"a", "b"}}},
		"a list with a number":      {of(decodeAs[[]string]([]any{"a", 2})), decoded{v: []string(nil), err: "item 2: a int, not a string"}},
		"a word as a list":          {of(decodeAs[[]string]("a")), decoded{v: []string(nil), err: "a string, not a []string"}},
		"a list of a text":          {of(decodeAs[[]map[string]any]([]any{map[string]any{}, "x"})), decoded{v: []map[string]any(nil), err: "item 2: a string, not a map[string]interface {}"}},
		"a config size":             {size("24px"), decoded{v: config.Px(24)}},
		"a map of a number":         {of(decodeTexts(map[string]any{"a": 1})), decoded{v: map[string]string(nil), err: "a: a int, not a string"}},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s: %#v, want %#v", name, tc.got, tc.want)
		}
	}
	if got := size("wide"); got.err == "" || got.v != (config.Size{}) {
		t.Errorf("a size of %q reads as %#v", "wide", got)
	}
}

type countedRefresh int

func (c *countedRefresh) refresh() { *c++ }

func TestARefusedWritePutsItsControlBack(t *testing.T) {
	var stored any = "kept"
	s := slotOf[string](memoryPlace(&stored, func(v any) bool { return v == "bad" }))
	var c countedRefresh
	s.commit(&c, "bad")
	if stored != "kept" || c != 1 {
		t.Errorf("a refused write left %v and put the control back %d times, want once", stored, c)
	}
	s.commit(&c, "good")
	s.clear(&c)
	if stored != nil || c != 1 {
		t.Errorf("writes that land left %v and refreshed the control %d times more", stored, c-1)
	}
}

func TestAChangeLeavesAValueItCannotReadAsItIs(t *testing.T) {
	stored := any([]any{"a", 2})
	var said error
	at := partPlace{valuePlace: memoryPlace(&stored, nil), say: func(err error) { said = err }}
	var c countedRefresh
	add := func(words []string) []string { return append(words, "b") }
	slotOf[[]string](at).change(&c, add)
	if !reflect.DeepEqual(stored, []any{"a", 2}) || said == nil || c != 1 {
		t.Errorf("changing a list holding a number wrote %v, said %v and refreshed %d times", stored, said, c)
	}
	stored = []any{"a"}
	slotOf[[]string](at).change(&c, add)
	if !reflect.DeepEqual(stored, []any{"a", "b"}) || c != 1 {
		t.Errorf("changing a list of words wrote %v and refreshed %d times", stored, c)
	}
}

// unlike is a value no editor of v's field reads.
func unlike(v any) any {
	switch v.(type) {
	case []any, map[string]any:
		return "lys-mistyped"
	}
	return []any{map[string]any{"lys": "mistyped"}}
}

// mistypedBackend holds a value of another type at path until it is
// mended.
type mistypedBackend struct {
	backend
	path   string
	mended *bool
	wrote  *any
}

func (b mistypedBackend) place(path string) valuePlace {
	p := b.backend.place(path)
	if path != b.path {
		return p
	}
	held, err := p.get()
	if err != nil {
		return p
	}
	return partPlace{
		valuePlace: p,
		read: func() (any, error) {
			if *b.mended {
				return held, nil
			}
			return unlike(held), nil
		},
		write: func(v any) error { *b.wrote = v; return nil },
	}
}

// editedRow is a row of a page, the config it edits and its field.
type editedRow struct {
	be   backend
	spec rowSpec
	meta config.FieldMeta
}

// editedRows are the rows of every page over the default configs that
// edit a field of k's config or w's, one a path.
func editedRows(k *kit, w *wmBackend) []editedRow {
	var out []editedRow
	seen := map[string]bool{}
	for _, sec := range layout(config.Defaults(), bothParts) {
		for _, p := range sec.pages {
			for _, s := range p.sections {
				for _, r := range s.flatRows() {
					if r.path == "" || r.action || seen[r.path] {
						continue
					}
					seen[r.path] = true
					var be backend = k.store
					if p.wm || r.wm {
						be = w
					}
					if meta, ok := be.field(r.path); ok {
						out = append(out, editedRow{be, r, meta})
					}
				}
			}
		}
	}
	return out
}

// Every row, a grid's cells among them, reads the value the default
// configs hold: each editor's type is the one its field has.
func TestNoRowOverTheDefaultConfigsIsUnreadable(t *testing.T) {
	k := lysWMKit(t, "")
	rows := editedRows(k, k.wm)
	if len(rows) == 0 {
		t.Fatal("no page has a row")
	}
	for _, r := range rows {
		row := newFieldRow(k, r.be, r.spec)
		if row.unread != nil {
			t.Errorf("%s: %v", r.spec.path, row.unread)
		}
		for _, grid := range treetest.All[*cellGrid](row.widget()) {
			for _, cell := range grid.cells {
				if err := newFieldRow(k, k.store, cell.spec).unread; err != nil {
					t.Errorf("%s, a cell of %s: %v", cell.spec.path, r.spec.path, err)
				}
			}
		}
	}
}

// Every row over a value of another type than its field's says so, writes
// nothing over it by showing it, and leaves the line once the value reads
// again.
func TestEveryRowSaysAValueItsControlCannotRead(t *testing.T) {
	k, w, _, _ := wmKit(t, "")
	unread := locale.T().Get("settings-row-unreadable")
	said := 0
	for _, r := range editedRows(k, w) {
		path := r.spec.path
		if !slices.Contains(copyableKinds, r.meta.Kind) && r.meta.Kind != config.FieldBool {
			continue
		}
		var wrote any
		mended := false
		row := newFieldRow(k, mistypedBackend{r.be, path, &mended, &wrote}, r.spec)
		if wrote != nil {
			t.Errorf("%s: showing a mistyped value wrote %v", path, wrote)
		}
		if row.root.problem == nil || !problemShown(row.root) || row.root.problem.Text() != unread {
			t.Errorf("%s: a mistyped value leaves the row saying nothing", path)
			continue
		}
		if row.root.problem.detail.Text() == "" {
			t.Errorf("%s: the row does not say what it holds", path)
		}
		mended = true
		row.refresh()
		if problemShown(row.root) {
			t.Errorf("%s: a value that reads again leaves the row saying %q", path, row.root.problem.Text())
		}
		said++
	}
	if said == 0 {
		t.Fatal("no row was given a mistyped value")
	}
}

// failingResets is a backend no reset of which lands.
type failingResets struct {
	backend
	err error
}

func (b failingResets) reset(string) error { return b.err }

func TestARowPutsBackARefusedSwitchAndSaysAResetThatFailed(t *testing.T) {
	const path = "bar.dropdown-shadow"
	k := testKit(t, "")
	refused := errors.New("refused")
	row := newFieldRow(k, refusingBackend{k.store, refused}, field(path))
	sw, ok := partAt[*toggle](row.ctl.widget())
	if !ok {
		t.Fatalf("%s is edited by a %T, not a switch", path, row.ctl)
	}
	was := sw.root.On()
	sw.root.ClickAt(widget.Point{})
	if sw.root.On() != was || !problemShown(row.root) || row.root.problem.Text() != locale.T().Get("settings-row-not-saved") {
		t.Errorf("a refused switch reads %v, was %v, its row saying %v", sw.root.On(), was, problemShown(row.root))
	}
	row = newFieldRow(k, failingResets{k.store, refused}, field(path))
	row.reset.button.OnClick()
	if !problemShown(row.root) || row.root.problem.Text() != locale.T().Get("settings-row-not-reset") || row.root.problem.detail.Text() != refused.Error() {
		t.Error("a reset that failed left its row silent")
	}
	row = newFieldRow(k, k.store, field(path))
	row.reset.button.OnClick()
	if problemShown(row.root) {
		t.Errorf("a reset that landed says %q", row.root.problem.Text())
	}
}

func TestTheFormsLysWMsKeysTakeReadWholeOrNotAtAll(t *testing.T) {
	read := func(v any, err error) any {
		if err != nil {
			return err.Error()
		}
		return v
	}
	for _, tc := range []struct{ name, got, want any }{
		{"one number for every side", read(decodeSides(4)), sides{px: [4]float64{4, 4, 4, 4}, one: true}},
		{"a number a side", read(decodeSides([]any{1, 2, 3, 4})), sides{px: [4]float64{1, 2, 3, 4}}},
		{"three sides", read(decodeSides([]any{1, 2, 3})), "3 sides, not 4"},
		{"a side in words", read(decodeSides([]any{1, 2, 3, "four"})), "item 4: a string, not a float64"},
		{"one border color", read(decodeBorder("blue")), border{colors: []string{"blue"}}},
		{"a gradient", read(decodeBorder(map[string]any{"colors": []any{"blue", "red"}, "angle": 45})), border{colors: []string{"blue", "red"}, angle: 45}},
		{"a gradient at a word", read(decodeBorder(map[string]any{"colors": []any{"blue"}, "angle": "up"})), "angle: a string, not a float64"},
		{"an offset", read(decodeOffset([]any{0, -4})), offset{0, -4}},
		{"half an offset", read(decodeOffset([]any{0})), "1 numbers, not [x, y]"},
		{"an offset of fractions", read(decodeOffset([]any{0, 1.5})), "item 2: a float64, not a int64"},
		{"a bezier", read(decodeBezier([]any{0, 0.5, 1, 1})), [4]float64{0, 0.5, 1, 1}},
		{"three of a bezier's numbers", read(decodeBezier([]any{0, 0.5, 1})), "3 numbers, not [x1, y1, x2, y2]"},
		{"a spring", read(decodeSpring(map[string]any{"stiffness": 200, "damping": 20.5})), wmconfig.Spring{Stiffness: 200, Damping: 20.5}},
		{"a spring in words", read(decodeSpring(map[string]any{"mass": "heavy"})), "mass: a string, not a float64"},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s: %#v, want %#v", tc.name, tc.got, tc.want)
		}
	}
}

func TestARowOfSeveralFieldsSaysAWriteRefusedAtAnyOfThem(t *testing.T) {
	k := testKit(t, "")
	refused := errors.New("refused")
	for name, tc := range map[string]struct {
		spec  rowSpec
		write func(ctl control) error
	}{
		"the capture tiles": {captureTilesRow(), func(ctl control) error { return mustPartAt[*captureTiles](ctl.widget()).hideAt.set(true) }},
		"the idle times":    {idleTimesRow(), func(ctl control) error { return mustPartAt[*idleTable](ctl.widget()).cells[1].times.slot.set(5) }},
		"a grid's cells": {surfaceAnimationTable(), func(ctl control) error {
			return mustPartAt[*choiceControl](mustPartAt[*cellGrid](ctl.widget()).cells[1].ctl.widget()).slot.set("fade")
		}},
	} {
		row := newFieldRow(k, refusingBackend{k.store, refused}, tc.spec)
		if err := tc.write(row.ctl); !errors.Is(err, refused) {
			t.Errorf("%s: the write past the first field says %v, want it refused", name, err)
		}
		if !problemShown(row.root) || row.root.problem.Text() != locale.T().Get("settings-row-not-saved") || row.root.problem.detail.Text() != refused.Error() {
			t.Errorf("%s: a write refused past the first field left the row silent", name)
		}
	}
}

// A key switched off holds false, not an object: its fields read as unset,
// not as unreadable, and the first one set makes it the object.
func TestTheFieldsOfAKeySwitchedOffAreUnset(t *testing.T) {
	k := testKit(t, "")
	stored := any(false)
	var said error
	at := partPlace{valuePlace: memoryPlace(&stored, nil), say: func(err error) { said = err }}
	sw := newWMSwitch(k, at, []cardField{{label: belowLineKey, item: func(k *kit, field func(key string) valuePlace) control {
		return newToggle(k, slotOf[bool](field("on")))
	}}})
	if said != nil || sw.choice.Selected() != switchOff {
		t.Fatalf("a key switched off shows choice %d and says %v", sw.choice.Selected(), said)
	}
	sw.choose(switchOn)
	if err := mustPartAt[*toggle](sw.fields[0].widget()).slot.set(true); err != nil || !reflect.DeepEqual(stored, map[string]any{"on": true}) {
		t.Errorf("setting a field of a key switched off stored %v, %v", stored, err)
	}
	stored = "sideways"
	if sw.refresh(); said == nil {
		t.Error("fields of a word say nothing")
	}
}
