package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// problemShown reports whether r's problem line shows.
func problemShown(r *settingRow) bool { return r.problem != nil && r.problem.root.Visible() }

// problemText is what r's problem line says, "" without one.
func problemText(r *settingRow) string {
	if r.problem == nil {
		return ""
	}
	return r.problem.Text()
}

func TestRowSaysWhyAValueWasRefused(t *testing.T) {
	k := testKit(t, "")
	const path = "styling.palette.bg"
	row := newFieldRow(k, k.store, field(path, withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newText(k, slotOf[string](s), false)
	})))
	entry := mustPartAt[*text](row.ctl.widget())
	if row.root.problem != nil {
		t.Fatal("a fresh row has a problem line")
	}
	entry.root.SelectAll()
	entry.root.Insert("#zz")
	entry.root.KeyAction(widget.KeyEnter, 0)
	if !refused(row, locale.T().Get("settings-row-not-saved"), "#zz") {
		t.Fatalf("a refused value says %q", problemText(row.root))
	}
	entry.root.SelectAll()
	entry.root.Insert("#102030")
	entry.root.KeyAction(widget.KeyEnter, 0)
	if problemShown(row.root) || k.store.value(path) != "#102030" {
		t.Errorf("an accepted value: problem shown %v, value %v", problemShown(row.root), k.store.value(path))
	}
	entry.root.SelectAll()
	entry.root.Insert("#zz")
	entry.root.KeyAction(widget.KeyEnter, 0)
	row.refreshSource()
	row.reset.button.ClickAt(widget.Point{})
	if problemShown(row.root) {
		t.Error("a reset kept the refusal up")
	}
}

func TestTextCommitsWhenItLosesTheKeys(t *testing.T) {
	k := testKit(t, "")
	const path = "modules.screenshot.label"
	entry := newText(k, slotAt[string](k.store, path), false)
	other := widget.NewSwitch(false)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(entry.widget(), false)
	root.Append(other, false)
	router := &widget.Router{Root: root}
	if err := router.SetFocus(entry.widget()); err != nil {
		t.Fatal(err)
	}
	entry.root.SelectAll()
	entry.root.Insert("Aarhus")
	if k.store.value(path) == "Aarhus" {
		t.Fatal("typing wrote before a commit")
	}
	if err := router.SetFocus(other); err != nil {
		t.Fatal(err)
	}
	if v := k.store.value(path); v != "Aarhus" || entry.badge.Visible() {
		t.Errorf("leaving the field: value %v, unsaved badge %v", v, entry.badge.Visible())
	}
	if err := router.SetFocus(entry.widget()); err != nil {
		t.Fatal(err)
	}
	if err := router.SetFocus(other); err != nil {
		t.Fatal(err)
	}
	if src := k.store.svc.Source(path); src != config.SourceRuntime {
		t.Errorf("leaving an unedited field changed the source to %v", src)
	}
}

func TestNarrowRangesGetSlidersThatWriteWhatTheyShow(t *testing.T) {
	k := testKit(t, "")
	var ints, floats any
	whole := autoSlider(t, k, config.FieldMeta{Kind: config.FieldInt, Min: 1, Max: 4}, &ints)
	whole.root.Knob.SetValue(2.6)
	if ints != int64(3) || whole.root.ValueLabel().Text() != "3" {
		t.Errorf("an int slider wrote %#v showing %q", ints, whole.root.ValueLabel().Text())
	}
	frac := autoSlider(t, k, config.FieldMeta{Kind: config.FieldFloat, Min: 0, Max: 1}, &floats)
	frac.root.Knob.SetValue(0.123456)
	if floats != 0.12 || frac.root.ValueLabel().Text() != "0.12" {
		t.Errorf("a float slider wrote %#v showing %q", floats, frac.root.ValueLabel().Text())
	}
	wide, err := autoEditor(k, placeHolding(int64(0)), "x", config.FieldMeta{Kind: config.FieldInt, Min: 0, Max: sliderSpan + 1})
	if _, ok := partAt[*number](wide.widget()); err != nil || !ok {
		t.Errorf("a range wider than a slider takes %T (%v), want the spin button", wide, err)
	}
}

func autoSlider(t *testing.T, k *kit, meta config.FieldMeta, stored *any) *slider {
	t.Helper()
	s := partPlace{read: func() (any, error) { return *stored, nil }, write: func(v any) error { *stored = v; return nil }}
	c, err := autoEditor(k, s, "x", meta)
	sl, ok := partAt[*slider](c.widget())
	if err != nil || !ok {
		t.Fatalf("%+v takes %T (%v), want a slider", meta, c, err)
	}
	return sl
}

func TestAnUnsetOptionalFractionInheritsUntilOverridden(t *testing.T) {
	k := testKit(t, "")
	var stored any
	s := memoryPlace(&stored, nil)
	c, err := autoEditor(k, s, "x", config.FieldMeta{Kind: config.FieldFloat, Min: -1, Max: 1, Optional: true})
	opt, ok := partAt[*optionalNumber](c.widget())
	if err != nil || !ok {
		t.Fatalf("an optional fraction takes %T (%v), want the optional spin", c, err)
	}
	if !opt.root.Empty() || opt.root.Value() != 0 {
		t.Fatalf("unset: empty %v from %v; want inherited, stepping from 0", opt.root.Empty(), opt.root.Value())
	}
	opt.root.KeyAction(widget.KeyUp, 0)
	if stored != 0.01 {
		t.Errorf("a step wrote %#v, want 0.01", stored)
	}
	emptySpin(opt.root.SpinButton)
	if stored != nil {
		t.Errorf("inheriting again left %#v", stored)
	}
}

func TestRowResetsAConfigValueToTheDefault(t *testing.T) {
	k := testKit(t, "bar:\n  dropdown-shadow: false\n")
	row := newFieldRow(k, k.store, field("bar.dropdown-shadow"))
	if !row.reset.button.Enabled() || row.reset.button.InlineStyle() != "" || row.reset.button.TooltipText() != locale.T().Get("settings-reset-setting") {
		t.Fatalf("a config value off the default: reset live %v, style %q, tooltip %q", row.reset.button.Enabled(), row.reset.button.InlineStyle(), row.reset.button.TooltipText())
	}
	row.reset.button.ClickAt(widget.Point{})
	row.refresh()
	if !mustPartAt[*toggle](row.ctl.widget()).root.On() || k.store.value("bar.dropdown-shadow") != true {
		t.Fatal("the reset did not bring the default back over the config")
	}
	if row.reset.button.Enabled() || row.reset.button.InlineStyle() == "" {
		t.Error("a row at its default keeps its reset shown")
	}
}

func TestSmallEnumsAreSegmentedControls(t *testing.T) {
	k := testKit(t, "")
	var stored any = "b"
	writes := 0
	s := partPlace{read: func() (any, error) { return stored, nil }, write: func(v any) error { stored = v; writes++; return nil }}
	c, err := autoEditor(k, s, "x", config.FieldMeta{Kind: config.FieldEnum, Variants: []string{"a", "b", "c"}})
	cc, ok := partAt[*choiceControl](c.widget())
	if err != nil || !ok || cc.pick.segments == nil {
		t.Fatalf("a three-variant enum takes %T (%v), want segments", c, err)
	}
	seg := cc.pick.segments
	if seg.Active() != 1 || writes != 0 {
		t.Fatalf("shows segment %d after %d writes, want the stored b silently", seg.Active(), writes)
	}
	r := &widget.Router{Root: cc.widget()}
	cc.root.Arrange(render.Rect{W: 400, H: 40})
	if err := r.SetFocus(treetest.All[*widget.ToggleButton](seg)[1]); err != nil {
		t.Fatal(err)
	}
	r.KeyAction(widget.KeyRight, 0)
	if stored != "c" || writes != 1 {
		t.Errorf("Right wrote %v (%d writes)", stored, writes)
	}
	stored = "a"
	cc.refresh()
	if seg.Active() != 0 || writes != 1 {
		t.Errorf("refresh: segment %d, %d writes", seg.Active(), writes)
	}
	for name, meta := range map[string]config.FieldMeta{
		"five variants": {Kind: config.FieldEnum, Variants: []string{"a", "b", "c", "d", "e"}},
		"long labels":   {Kind: config.FieldEnum, Variants: []string{"a-very-long-variant", "another-long-variant"}},
	} {
		if c, _ := autoEditor(k, s, "x", meta); mustPartAt[*choiceControl](c.widget()).pick.drop == nil {
			t.Errorf("%s take segments, want the dropdown", name)
		}
	}
}
