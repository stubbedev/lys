package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func TestAChipsRemoveButtonIsNamedInEveryLanguage(t *testing.T) {
	available, err := locale.Assets().Available()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, lang := range available {
		tr, err := i18n.Select(locale.Assets(), []i18n.LangID{lang})
		if err != nil {
			t.Fatal(err)
		}
		if !tr.Has("settings-chip-remove") {
			t.Errorf("%s: no settings-chip-remove", lang)
		}
		name := chipRemoveName(tr)("Uhr")
		if !strings.Contains(name, "Uhr") || strings.Contains(name, "No localization") {
			t.Errorf("%s: the remove button reads %q, which does not name the chip", lang, name)
		}
		names[lang.String()] = name
	}
	if got, want := i18n.Unisolated(names["de"]), "Uhr entfernen"; got != want {
		t.Errorf("de: the remove button reads %q, want %q", got, want)
	}
	for lang, name := range names {
		if lang != "en-US" && name == names["en-US"] {
			t.Errorf("%s: the remove button reads the English %q", lang, name)
		}
	}
}

func TestATemplateSplitsIntoPlaceholdersAndTextAndJoinsBack(t *testing.T) {
	tokens := []string{"{percent}", "{time}", "{p}"}
	for _, tmpl := range []string{"{percent}% · {time}", "Bat {percent}", "", "{percent}{time}", "{p}{percent}", "plain text"} {
		if got := joinSegments(parseTemplate(tmpl, tokens, nil)); got != tmpl {
			t.Errorf("%q came back as %q", tmpl, got)
		}
	}
	segs := parseTemplate("{percent}% · {time}", tokens, nil)
	want := []segment{{token: "{percent}"}, {text: "% · "}, {token: "{time}"}}
	if !slices.Equal(segs, want) {
		t.Errorf("segments %+v, want %+v", segs, want)
	}
	if segs := parseTemplate("{percent}", []string{"{p}", "{percent}"}, nil); len(segs) != 1 || segs[0].token != "{percent}" {
		t.Errorf("a longer token was cut by a shorter one: %+v", segs)
	}
}

func TestTheLabelBuilderShowsChipsAndBuildsTheTemplate(t *testing.T) {
	const path = "modules.battery.format"
	ps := config.Placeholders(path)
	k := testKit(t, "modules:\n  battery:\n    format: \""+ps[0].Token+" x\"\n")
	b := mustPartAt[*labelBuilder](shellControl(t, k, path).widget())
	if b.parts.chips.Len() != 2 {
		t.Fatalf("%d chips for a placeholder and a text", b.parts.chips.Len())
	}
	fp := &fakePickers{}
	k.pickers = fp
	b.parts.pickPart()
	opts := b.parts.options()
	sep := opts[len(opts)-1].value
	b.parts.segs = append(b.parts.segs, segment{text: sep})
	b.parts.write()
	if v := k.store.value(path); v != ps[0].Token+" x"+sep {
		t.Fatalf("adding a separator stored %v", v)
	}
	if b.parts.chips.Len() != 2 {
		t.Errorf("text next to text reads back as %d chips, want one text chip", b.parts.chips.Len())
	}
	b.parts.segs = slices.Delete(b.parts.segs, 1, 2)
	b.parts.write()
	if v := k.store.value(path); v != ps[0].Token {
		t.Errorf("removing the text stored %v", v)
	}
	if b.raw.root.Visible() {
		t.Error("the raw template shows before Edit as text was chosen")
	}
	b.toggle.root.OnClick()
	if !b.raw.root.Visible() {
		t.Error("Edit as text did not show the raw template")
	}
}

func TestATimeFormatIsBuiltFromNamedParts(t *testing.T) {
	const path = "modules.clock.format"
	k := testKit(t, "modules:\n  clock:\n    format: \"%H:%M\"\n")
	b := mustPartAt[*labelBuilder](shellControl(t, k, path).widget())
	want := []segment{{token: "%H"}, {text: ":"}, {token: "%M"}}
	if !slices.Equal(b.parts.segs, want) {
		t.Fatalf("%%H:%%M reads as %+v, want %+v", b.parts.segs, want)
	}
	if got := b.parts.chipText(b.parts.segs[0]); got == "%H" || got == "" {
		t.Errorf("the hour chip reads %q, not a name", got)
	}
	var whole, parts int
	for _, o := range b.parts.options() {
		switch {
		case slices.Contains(strftimePresets, o.value):
			whole++
		case o.value == "%-d":
			parts++
		}
	}
	if whole != len(strftimePresets) || parts != 1 {
		t.Errorf("the picker offers %d whole formats and %d day-without-zero parts", whole, parts)
	}
	b.parts.segs = slices.Insert(b.parts.segs, 0, segment{token: "%-d"}, segment{text: " "})
	b.parts.write()
	if v := k.store.value(path); v != "%-d %H:%M" {
		t.Errorf("adding a day stored %v", v)
	}
	for _, s := range parseTemplate("%%H", b.parts.tokens(), b.parts.kind.escapes) {
		if s.token == "%H" {
			t.Error("an escaped percent was read as the hour")
		}
	}
}

func TestATemplatedCommandIsBuiltFromItsPlaceholders(t *testing.T) {
	const path = "launcher.ssh.command"
	k := testKit(t, "")
	b := mustPartAt[*labelBuilder](shellControl(t, k, path).widget())
	tokens := b.parts.tokens()
	for _, want := range []string{"{terminal}", "{ssh-client}", "{host}"} {
		if !slices.Contains(tokens, want) {
			t.Errorf("the connect command offers %q, not %s", tokens, want)
		}
	}
	if !strings.Contains(b.preview.Text(), "example.org") {
		t.Errorf("preview %q", b.preview.Text())
	}
	if _, ok := partAt[*choiceEditor](shellControl(t, k, "modules.power.lock-command").widget()); !ok {
		t.Error("a command without placeholders left the command picker")
	}
}

// styledLabelBuilder is path's label builder over configYAML, laid out
// by relayOut, which it has run once.
func styledLabelBuilder(t *testing.T, path, configYAML string) (k *kit, b *labelBuilder, relayOut func()) {
	t.Helper()
	k = testKit(t, configYAML)
	b = mustPartAt[*labelBuilder](shellControl(t, k, path).widget())
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(b.widget(), false)
	relayOut = func() { styledLayOut(k, root, 700) }
	relayOut()
	return k, b, relayOut
}

// doubleCentreY is twice r's vertical centre, exact in whole pixels.
func doubleCentreY(r render.Rect) int { return 2*r.Y + r.H }

// centredOn reports whether a and b share a vertical centre as closely
// as whole pixels allow: within half a pixel, as a box of odd height
// centred on one of even height can only be.
func centredOn(a, b render.Rect) bool { return abs(doubleCentreY(a)-doubleCentreY(b)) <= 1 }

// A box shares a centre with another to within half a pixel, never a
// whole one.
func TestCentredOnAllowsHalfAPixelAndNoMore(t *testing.T) {
	button := render.Rect{H: 36}
	for _, r := range []render.Rect{{Y: 5, H: 25}, {Y: 6, H: 24}} {
		if !centredOn(r, button) {
			t.Errorf("%+v is not centred on %+v", r, button)
		}
	}
	for _, r := range []render.Rect{{Y: 4, H: 25}, {Y: 5, H: 24}} {
		if centredOn(r, button) {
			t.Errorf("%+v, a pixel off, is centred on %+v", r, button)
		}
	}
}

// The add button is centred on the chip row it ends, not on the chips,
// preview and toggle below it.
func TestAFormatsAddButtonCentresOnItsChipRow(t *testing.T) {
	const path = "modules.ram.format"
	ps := config.Placeholders(path)
	_, b, _ := styledLabelBuilder(t, path, "modules:\n  ram:\n    format: \""+ps[0].Token+"%\"\n")
	if b.parts.chips.Len() == 0 {
		t.Fatal("no chips")
	}
	if chips, add := b.parts.chips.ChipAt(0).Bounds(), b.parts.add.Bounds(); !centredOn(chips, add) {
		t.Errorf("the chips centre at y %d/2, the add button at %d/2", doubleCentreY(chips), doubleCentreY(add))
	}
}

// A format emptied of its parts says it is empty in the chips' place,
// in a row no taller than its add button, and shows no bare preview.
func TestAnEmptyFormatReadsAsEmptyWithoutABarePreview(t *testing.T) {
	const path = "modules.ram.format"
	ps := config.Placeholders(path)
	k, b, relayOut := styledLabelBuilder(t, path, "modules:\n  ram:\n    format: \""+ps[0].Token+"\"\n")
	if !b.parts.chips.Visible() || b.parts.empty.Visible() || !b.preview.root.Visible() {
		t.Fatalf("with a part: chips %v, empty %v, preview %v", b.parts.chips.Visible(), b.parts.empty.Visible(), b.preview.root.Visible())
	}
	b.parts.removeSegment(0)
	if v := k.store.value(path); v != "" {
		t.Fatalf("removing the only part stored %v", v)
	}
	if b.parts.chips.Visible() || !b.parts.empty.Visible() || b.preview.root.Visible() {
		t.Fatalf("emptied: chips %v, empty %v, preview %v", b.parts.chips.Visible(), b.parts.empty.Visible(), b.preview.root.Visible())
	}
	if got, want := b.parts.empty.Text(), locale.T().Get("settings-format-empty"); got != want {
		t.Errorf("the empty format reads %q, want %q", got, want)
	}
	relayOut()
	if row, add := b.parts.root.Bounds().H, b.parts.add.Bounds().H; row != add {
		t.Errorf("the emptied parts row is %dpx tall, its add button %dpx", row, add)
	}
	if empty, add := b.parts.empty.Bounds(), b.parts.add.Bounds(); !centredOn(empty, add) {
		t.Errorf("the empty line centres at y %d/2, the add button at %d/2", doubleCentreY(empty), doubleCentreY(add))
	}
}

// A format's text reads plainly on its chip, each whitespace character
// a dimmed mark, so a space never reads as an empty pair of quotes; the
// picker offers separators the same way.
func TestAFormatsTextChipsReadPlainWithTheirSpacesMarked(t *testing.T) {
	k := testKit(t, "modules:\n  clock:\n    format: \"%H:%M - %S\"\n")
	b := mustPartAt[*labelBuilder](shellControl(t, k, "modules.clock.format").widget())
	var texts []string
	for _, chip := range b.parts.chips.Chips() {
		if chip.HasClass("label-builder-text") {
			texts = append(texts, chip.Text())
		}
	}
	if want := []string{":", spaceMark + "-" + spaceMark}; !slices.Equal(texts, want) {
		t.Fatalf("the text chips read %q, want %q", texts, want)
	}
	dash := b.parts.chips.ChipAt(3)
	marks := treetest.WithClass(dash, "label-builder-space")
	if len(marks) != 2 {
		t.Fatalf("the dash's chip marks %d spaces", len(marks))
	}
	for _, m := range marks {
		if !widget.HasClass(m, css.DimLabel) {
			t.Error("a space mark is not dimmed")
		}
	}
	if marks := treetest.WithClass(b.parts.chips.ChipAt(1), "label-builder-space"); len(marks) != 0 {
		t.Errorf("the colon's chip marks %d spaces", len(marks))
	}
	for _, o := range b.parts.options() {
		if strings.ContainsAny(o.label, "“”") {
			t.Errorf("the picker offers %q in quotes", o.label)
		}
	}
}

// A format row's reset sits on its parts' line just ahead of their add
// button, not on the title line above it; hidden, it takes no room
// there, so the chips wrap only where the line runs out.
func TestAFormatRowsResetSitsBesideItsAdd(t *testing.T) {
	k := testKit(t, "")
	r := newFieldRow(k, k.store, field("modules.clock.format"))
	if err := k.store.set("modules.clock.format", "%H"); err != nil {
		t.Fatal(err)
	}
	r.refresh()
	if !r.reset.shown() {
		t.Fatal("an overridden format shows no reset")
	}
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(r.widget(), false)
	styledLayOut(k, root, 900)
	b := mustPartAt[*labelBuilder](r.ctl.widget())
	kids := b.parts.root.Children()
	at := slices.Index(kids, widget.Widget(b.parts.add))
	if at < 1 || kids[at-1] != widget.Widget(r.reset.button) {
		t.Fatal("the reset is not just ahead of the parts' add button")
	}
	reset, add := r.reset.button.Bounds(), b.parts.add.Bounds()
	if reset.Y+reset.H/2 != add.Y+add.H/2 {
		t.Errorf("the reset's middle is at y=%d, the add's at %d", reset.Y+reset.H/2, add.Y+add.H/2)
	}
	k.store.unset("modules.clock.format")
	r.refresh()
	styledLayOut(k, root, 900)
	if body := b.parts.root.body.Bounds(); r.reset.shown() || body.X+body.W+widget.Current().Spacing != b.parts.add.Bounds().X {
		t.Errorf("with the reset hidden the parts end at %d, the add starts at %d", body.X+body.W, b.parts.add.Bounds().X)
	}
}

// The chips stood 17px over the preview on one line but 10px once they
// wrapped, the add button's height pushing the one-line row taller. The
// preview stands one gap under the chips' last line however many lines
// they take, the first line still centred on the add button.
func TestAFormatsPreviewStandsOneGapUnderItsChips(t *testing.T) {
	const path = "modules.ram.format"
	ps := config.Placeholders(path)
	gap := func(format string) (int, int) {
		_, b, _ := styledLabelBuilder(t, path, "modules:\n  ram:\n    format: \""+format+"\"\n")
		chips, preview := b.parts.chips.Bounds(), b.preview.root.Bounds()
		return preview.Y - (chips.Y + chips.H), len(chipLines(b))
	}
	one, lines := gap(ps[0].Token)
	if lines != 1 {
		t.Fatalf("one part lies on %d lines", lines)
	}
	long := strings.Repeat(ps[0].Token+" — ", 12)
	wrapped, lines := gap(long)
	if lines < 2 {
		t.Fatalf("twelve parts lie on %d line", lines)
	}
	if one != wrapped {
		t.Errorf("the preview stands %dpx under one line of chips and %dpx under %d", one, wrapped, lines)
	}
}

// chipLines are the distinct tops of b's chips, one a line.
func chipLines(b *labelBuilder) []int {
	var tops []int
	for _, c := range b.parts.chips.Chips() {
		if y := c.Bounds().Y; !slices.Contains(tops, y) {
			tops = append(tops, y)
		}
	}
	return tops
}

// A page holding format editors comes to rest: their parts' rows lay out
// once, where moving the chips down after the row placed them moved them
// back every frame, repainting them forever.
func TestAPageOfFormatEditorsComesToRest(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "audio")
	if len(treetest.WithClass(win.page, "label-builder")) == 0 {
		t.Fatal("the audio page holds no format editor")
	}
	for i := range 3 {
		if f := d.frame(t); f.Painted != 0 {
			t.Errorf("frame %d at rest paints %d device px, want none", i, f.Painted)
		}
	}
}
