package settings

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/widget"
)

func envEditor(t *testing.T, k *kit, w *wmBackend) *listEditor[pair] {
	t.Helper()
	c, ok := partAt[*listEditor[pair]](fieldControl(k, w, wmField("env", wmEnvRow)).widget())
	if !ok {
		t.Fatal("the environment is not a table")
	}
	return c
}

func TestAKnownVariableIsPickedByWhatItDoesAndFillsItsValue(t *testing.T) {
	k, w, _, _ := wmKit(t, "env:\n  EDITOR: nvim\n")
	c := envEditor(t, k, w)
	if len(c.items) != 1 || c.items[0].itemValue() != [2]string{"EDITOR", "nvim"} {
		t.Fatalf("rows %v", c.values())
	}
	c.end.add.ClickAt(widget.Point{})
	row, ok := partAt[*envItem](c.items[1].widget())
	if !ok {
		t.Fatalf("a new row is a %T", c.items[1])
	}
	p := openChoices(t, k, row.names)
	if !slices.Contains(p.all, "MOZ_ENABLE_WAYLAND") {
		t.Fatalf("offered %q", p.all)
	}
	p.pick(t, "MOZ_ENABLE_WAYLAND")
	if got := w.value("env"); !reflect.DeepEqual(got, map[string]any{"EDITOR": "nvim", "MOZ_ENABLE_WAYLAND": "1"}) {
		t.Fatalf("stored %v", got)
	}
	if row.problem.Visible() {
		t.Fatal("a valid name shows a problem")
	}
}

func TestAVariableNameThatCannotBeOneIsShownAndNotStored(t *testing.T) {
	k, w, _, _ := wmKit(t, "")
	c := envEditor(t, k, w)
	c.end.add.ClickAt(widget.Point{})
	row := mustPartAt[*envItem](c.items[0].widget())
	for _, name := range []string{"1PATH", "MY-VAR", "A B"} {
		if err := row.names.slot.set(name); err != nil {
			t.Fatal(err)
		}
		row.entry.SetText("x")
		if !row.problem.Visible() {
			t.Errorf("%q shows no problem", name)
		}
		if got, _ := w.value("env").(map[string]any); len(got) != 0 {
			t.Errorf("%q stored %v", name, got)
		}
	}
	if err := row.names.slot.set("MY_VAR2"); err != nil {
		t.Fatal(err)
	}
	if got := w.value("env"); !reflect.DeepEqual(got, map[string]any{"MY_VAR2": "x"}) || row.problem.Visible() {
		t.Fatalf("a valid name stored %v, problem %v", got, row.problem.Visible())
	}
}

// The environment split each row half and half between name and value,
// so ELECTRON_OZONE_PLATFORM_HINT panned in its field beside a value of
// four letters. Every known name reads whole in its field, and the
// values beside the names start at one x.
func TestEveryKnownVariableNameReadsWholeBesideItsValue(t *testing.T) {
	var env strings.Builder
	env.WriteString("env:\n")
	for _, v := range knownVariables {
		fmt.Fprintf(&env, "  %s: %q\n", v.name, v.value)
	}
	k, w, _, _ := wmKit(t, env.String())
	c := envEditor(t, k, w)
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(widget.NewItemGroup(k.row("Environment", "").withControl(c.widget())), false)
	styledLayOut(k, box, windowWidth)
	valueAt := map[int]bool{}
	for _, it := range c.items {
		e := mustPartAt[*envItem](it.widget())
		field := e.names.combo.Entry()
		if need, got := huggingWidth(field), field.Bounds().W; got < need {
			t.Errorf("%s needs %dpx, its field is %dpx", e.name, need, got)
		}
		valueAt[e.entry.Bounds().X] = true
	}
	if len(c.items) != len(knownVariables) || len(valueAt) != 1 {
		t.Errorf("%d rows' values start at %v, want one x", len(c.items), valueAt)
	}
}

// huggingWidth is the width e asks for to show its text whole, its own
// sizing given back after.
func huggingWidth(e *widget.Entry) int {
	least, most := e.WidthChars()
	text, sample := e.TextWidth(), e.WidthText()
	defer func() {
		e.SetWidthChars(least, most)
		e.SetTextWidth(text)
		e.SetWidthText(sample)
	}()
	e.SetWidthChars(0, 0)
	e.SetTextWidth(0)
	e.SetWidthText("")
	return e.Measure(widget.Row, widget.Unknown).Nat
}

// On Rules & Session at the default window an environment variable's
// long name was cut in its field: the line squeezed the name before the
// value. The name stays whole beside the value while the line holds
// both, and a line too narrow for that stacks the name over the value.
func TestAnEnvironmentLineStacksItsNameOverItsValueRatherThanCutIt(t *testing.T) {
	var env strings.Builder
	env.WriteString("env:\n")
	for _, v := range knownVariables {
		fmt.Fprintf(&env, "  %s: %q\n", v.name, v.value)
	}
	for _, tc := range []struct {
		width   int
		stacked bool
	}{{windowWidth, false}, {600, false}, {480, true}} {
		k, w, _, _ := wmKit(t, env.String())
		c := envEditor(t, k, w)
		box := widget.NewBox(widget.Column, 0, 0)
		box.Append(widget.NewItemGroup(k.row("Environment", "").withControl(c.widget())), false)
		styledLayOut(k, box, tc.width)
		for _, it := range c.items {
			e := mustPartAt[*envItem](it.widget())
			field := e.names.combo.Entry()
			if need, got := huggingWidth(field), field.Bounds().W; got < need && !tc.stacked {
				t.Errorf("at %dpx %s needs %dpx, its field is %dpx", tc.width, e.name, need, got)
			}
			name, value := e.names.root.Bounds(), e.entry.Bounds()
			if under := value.Y >= name.Y+name.H; under != tc.stacked {
				t.Errorf("at %dpx %s's value at %v stands under its name at %v: %v, want %v", tc.width, e.name, value, name, under, tc.stacked)
			}
		}
	}
}

func TestAVariableWrittenAsABareNumberReadsAndStaysAsItsText(t *testing.T) {
	k, w, _, files := wmKit(t, "env: {XCURSOR_SIZE: 24, EDITOR: nvim}\n")
	c := envEditor(t, k, w)
	if got, want := c.values(), []pair{{"EDITOR", "nvim"}, {xcursor.SizeEnv, "24"}}; !slices.Equal(got, want) {
		t.Fatalf("the variables read %v, want %v", got, want)
	}
	mustPartAt[*envItem](c.items[0].widget()).entry.SetText("hx")
	if got := fileText(t, files.runtime); strings.Contains(got, `XCURSOR_SIZE: ""`) || !strings.Contains(got, "24") || !strings.Contains(got, "hx") {
		t.Errorf("editing one variable wrote %q", got)
	}
}
