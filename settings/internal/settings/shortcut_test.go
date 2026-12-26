package settings

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func TestTheRecorderAndLysWMsFormConvertBothWays(t *testing.T) {
	k := testKit(t, "")
	r := k.wmChordRecorder("probe")
	for accel, chord := range map[string]string{
		"Shift+Super+K":       "SUPER + SHIFT + K",
		"Ctrl+Alt+Delete":     "CTRL + ALT + Delete",
		"Return":              "Return",
		"Super+XF86AudioMute": "SUPER + XF86AudioMute",
	} {
		r.SetAccel(accel)
		if got := recorderChord(r); got != chord {
			t.Errorf("%s: chord %q, want %q", accel, got, chord)
		}
		r.SetAccel("")
		if !showChord(r, chord) || r.Accel() != accel {
			t.Errorf("%s: accelerator %q, want %q", chord, r.Accel(), accel)
		}
	}
	for tap, chord := range map[widget.Tap]string{
		widget.NewTap(widget.ModSuper, 0):                             "SUPER",
		widget.NewTap(widget.ModSuper, widget.ModCtrl):                "CTRL + SUPER",
		widget.NewTap(widget.ModShift, widget.ModSuper|widget.ModAlt): "SUPER + ALT + SHIFT",
	} {
		r.SetTap(tap)
		if got := recorderChord(r); got != chord {
			t.Errorf("%v: chord %q, want %q", tap, got, chord)
		}
		r.SetAccel("Ctrl+Q")
		shown := showChord(r, chord)
		if got, ok := r.Tap(); !shown || !ok || got != tap || r.Accel() != "" {
			t.Errorf("%s: the recorder shows tap %v %v, accelerator %q", chord, got, ok, r.Accel())
		}
	}
	if !showChord(r, "win+shift+q") || r.Accel() != "Shift+Super+Q" {
		t.Errorf("aliases and case: %q", r.Accel())
	}
	if !showChord(r, "control + super_l") || recorderChord(r) != "CTRL + SUPER" {
		t.Errorf("a tap's aliases and case: %q", recorderChord(r))
	}
	for _, none := range []string{"SUPER + ", "HYPER + K", "SUPER + mouse:272", "SUPER + mouse_down", "SUPER + Super_L"} {
		r.SetAccel("Ctrl+Q")
		if showChord(r, none) || recorderChord(r) != "" {
			t.Errorf("%q records as %q, want nothing", none, recorderChord(r))
		}
	}
	if !showChord(r, "") || recorderChord(r) != "" {
		t.Error("an empty recorder records a chord")
	}
}

func TestChordsThatMeanTheSameKeyClashInOnePass(t *testing.T) {
	chords := []string{"SUPER + SHIFT + K", "SUPER + Q", "shift+super+k", "", "SUPER + Return", "WIN + q"}
	calls := 0
	partner := chordClashes(chords, func(s string) chordIdentity { calls++; return identifyChord(s) })
	if want := []int{2, 5, 0, -1, -1, 1}; !slices.Equal(partner, want) {
		t.Fatalf("partners %v, want %v", partner, want)
	}
	if calls != len(chords)-1 {
		t.Fatalf("%d normalisations for %d chords, want one each", calls, len(chords)-1)
	}
}

func TestTapChordsClashAsChords(t *testing.T) {
	chords := []string{"SUPER", "CTRL + SUPER", "super_l", "SUPER + CTRL", "ctrl + Super_R", "SUPER + Super_L", "win"}
	partner := chordClashes(chords, identifyChord)
	if want := []int{2, 4, 0, -1, 1, -1, 0}; !slices.Equal(partner, want) {
		t.Fatalf("partners %v, want %v", partner, want)
	}
}

// keycapTexts are the texts of the keycaps under root, in order.
func keycapTexts(root widget.Widget) []string {
	var out []string
	for _, w := range treetest.WithClass(root, css.Keycap) {
		if l, ok := w.(*widget.Label); ok {
			out = append(out, l.Text())
		}
	}
	return out
}

func bindCards(t *testing.T, declared string) (*cardList, wmFiles) {
	t.Helper()
	k, w, _, files := wmKit(t, declared)
	c := mustPartAt[*shortcutTable](fieldControl(k, w, wmShortcutsRow()).widget()).main
	layOutCards(c)
	return c, files
}

func openCard(c *cardList, i int) {
	treetest.WithClass(c.cards[i].root, "card-disclose")[0].(*widget.Button).ClickAt(widget.Point{})
}

// clashShown reports whether cd shows a clash.
func clashShown(cd *card) bool { return cd.clash != nil && cd.clash.Visible() }

// A clash marks both binds, and a card that never clashed builds no
// clash row: a long list's cards build none until one clashes (#577).
func TestAClashMarksBothBindsAndReplaceLeavesOne(t *testing.T) {
	c, files := bindCards(t, "binds:\n  - {chord: SUPER + Q, action: kill}\n  - {chord: SUPER + Return, action: exec foot}\n")
	if c.cards[0].clash != nil || c.cards[1].clash != nil {
		t.Fatal("cards with distinct chords built a clash row")
	}
	if err := c.fieldSlot(1, "chord").set("super + q"); err != nil {
		t.Fatal(err)
	}
	if !clashShown(c.cards[0]) || !clashShown(c.cards[1]) {
		t.Fatal("a chord used twice is not marked on both binds")
	}
	if !strings.Contains(c.cards[1].clashMsg.Text(), "Close window") {
		t.Fatalf("the clash names %q, not the other bind", c.cards[1].clashMsg.Text())
	}
	treetest.Button(t, c.cards[1].clash, "Replace").OnClick()
	got := fileText(t, files.runtime)
	if strings.Count(strings.ToLower(got), "super + q") != 1 || strings.Contains(got, "kill") {
		t.Fatalf("after Replace the overrides are %q, want one bind on the chord, the replacing one", got)
	}
	if clashShown(c.cards[0]) || clashShown(c.cards[1]) {
		t.Fatal("the clash stays after Replace")
	}
	if len(c.cards) != 2 || c.local[0]["chord"] != nil {
		t.Fatalf("the replaced bind is kept to record a new chord: %d cards, %v", len(c.cards), c.local[0])
	}
}

// A list finds its clashes when a built card asks for them: a bind list
// none of whose cards a layout has built reads no other bind's chord,
// and once one is built the list reads them to mark it (#577).
func TestABindListReadsOtherChordsOnlyForABuiltCard(t *testing.T) {
	k, w, _, _ := wmKit(t, "binds:\n  - {chord: SUPER + Q, action: kill}\n  - {chord: SUPER + Return, action: exec foot}\n")
	c := mustPartAt[*shortcutTable](fieldControl(k, w, wmShortcutsRow()).widget()).main
	reads := 0
	others := c.spec.clashOthers
	c.spec.clashOthers = func() []clashOwner {
		reads++
		return others()
	}
	c.validate()
	if reads != 0 {
		t.Fatalf("a list with no card built read the other chords %d times", reads)
	}
	layOutCards(c)
	if reads == 0 {
		t.Fatal("building the list's cards read no other chord to mark them")
	}
}

func TestTheChordIsRecordedAndWrittenInLysWMsSyntax(t *testing.T) {
	c, files := bindCards(t, "binds:\n  - {chord: SUPER + Q, action: kill}\n")
	openCard(c, 0)
	ed, ok := partAt[*chordEditor](c.cards[0].controls[slices.IndexFunc(c.spec.fields, func(f cardField) bool { return f.label == "wm-binds-chord" })].widget())
	if !ok {
		t.Fatalf("the chord field is %T, want a recorder", c.cards[0].controls[0])
	}
	if ed.recorder.Accel() != "Super+Q" || !ed.recorder.Visible() || ed.text.root.Visible() {
		t.Fatalf("the recorder shows %q", ed.recorder.Accel())
	}
	ed.recorder.StartRecording()
	ed.recorder.RecordPress(xkb.KeySuperL, 0)
	ed.recorder.RecordPress(xkb.KeyShiftL, widget.ModSuper)
	ed.recorder.RecordPress(xkb.Keysym('K'), widget.ModSuper|widget.ModShift)
	if got := fileText(t, files.runtime); !strings.Contains(got, "chord: SUPER + SHIFT + K") {
		t.Fatalf("%q", got)
	}
}

func TestATapChordIsShownAndRecordedAsLysWMBindsIt(t *testing.T) {
	c, files := bindCards(t, "binds:\n  - {chord: CTRL + SUPER_L, action: kill}\n")
	openCard(c, 0)
	ed := firstPart[*chordEditor](t, c.cards[0].root)
	if got, ok := ed.recorder.Tap(); !ok || got != widget.NewTap(widget.ModSuper, widget.ModCtrl) || !ed.recorder.Visible() || ed.text.root.Visible() {
		t.Fatalf("the tap chord shows tap %v %v, recorder %v, text %v", got, ok, ed.recorder.Visible(), ed.text.root.Visible())
	}
	if got := keycapTexts(ed.recorder); !slices.Equal(got, []string{"Ctrl", "Super"}) {
		t.Fatalf("the recorder's keycaps %v, want [Ctrl Super]", got)
	}
	ed.recorder.StartRecording()
	ed.recorder.RecordPress(xkb.KeyAltL, 0)
	ed.recorder.RecordPress(xkb.KeyShiftL, widget.ModAlt)
	ed.recorder.RecordRelease(xkb.KeyShiftL)
	if got := fileText(t, files.runtime); !strings.Contains(got, "chord: ALT + SHIFT") {
		t.Fatalf("a recorded tap wrote %q", got)
	}
	ed.recorder.StartRecording()
	ed.recorder.RecordPress(xkb.KeySuperL, 0)
	ed.recorder.RecordPress(xkb.Keysym('k'), widget.ModSuper)
	ed.recorder.RecordRelease(xkb.KeySuperL)
	if got := fileText(t, files.runtime); !strings.Contains(got, "chord: SUPER + K") {
		t.Fatalf("a key pressed while Super is down wrote %q, want the key and no tap", got)
	}
}

func TestARecordedTapClashesWithTheBindHoldingIt(t *testing.T) {
	k, w, _, files := wmKit(t, "binds:\n  - {chord: SUPER, action: exec rofi}\n  - {chord: SUPER + Space, action: global dev.stubbe.lys.shell:launcher}\n")
	e := mustPartAt[*bindRecorders](fieldControl(k, w, launcherShortcutRow()).widget())
	chord := e.chords[0]
	chord.recorder.StartRecording()
	chord.recorder.RecordPress(xkb.KeySuperR, 0)
	chord.recorder.RecordRelease(xkb.KeySuperR)
	if got := fileText(t, files.runtime); strings.Count(got, "chord: SUPER\n") != 2 {
		t.Fatalf("the tap recorded for the launcher wrote %q", got)
	}
	e.refresh()
	if !chord.clash.Visible() || !strings.Contains(i18n.Unisolated(chord.clash.Text()), "Super") {
		t.Fatalf("a tap another bind holds reads %v %q", chord.clash.Visible(), chord.clash.Text())
	}
	chord.recorder.StartRecording()
	chord.recorder.RecordPress(xkb.KeyControlL, 0)
	chord.recorder.RecordPress(xkb.KeySuperL, widget.ModCtrl)
	chord.recorder.RecordRelease(xkb.KeySuperL)
	e.refresh()
	if chord.clash.Visible() {
		t.Fatalf("Super tapped with Ctrl held clashes with Super tapped alone: %q", chord.clash.Text())
	}
}

func TestAModeCanBeEnteredByATap(t *testing.T) {
	tb, _, _, files := shortcutTableOf(t, modesConfig)
	tb.add.OnClick()
	tb.adding.name.SetText("move")
	tb.adding.chord.StartRecording()
	tb.adding.chord.RecordPress(xkb.KeyAltR, 0)
	tb.adding.chord.RecordRelease(xkb.KeyAltR)
	tb.addMode(tb.adding.name.Text(), recorderChord(tb.adding.chord))
	if tb.adding.problem.root.Visible() {
		t.Fatalf("adding a mode entered by a tap says %q", tb.adding.problem.Text())
	}
	binds, _ := runtimeTree(t, files)[bindsKey].([]any)
	last, _ := binds[len(binds)-1].(map[string]any)
	if last[chordKey] != "ALT" || last[actionKey] != enterModeAction("move") {
		t.Fatalf("the bind entering the mode is %v", last)
	}
}

func TestAMouseChordIsEditedAsText(t *testing.T) {
	c, _ := bindCards(t, "binds:\n  - {chord: SUPER + mouse:272, action: movewindow}\n")
	openCard(c, 0)
	ed := firstPart[*chordEditor](t, c.cards[0].root)
	if ed.recorder.Visible() || !ed.text.root.Visible() || ed.text.root.Text() != "SUPER + mouse:272" {
		t.Fatalf("recorder %v, text %v %q", ed.recorder.Visible(), ed.text.root.Visible(), ed.text.root.Text())
	}
}

func TestTheActionOffersLysWMsActions(t *testing.T) {
	c, _ := bindCards(t, "binds:\n  - {chord: SUPER + Q, action: kill}\n")
	openCard(c, 0)
	ed := firstPart[*wmActionEditor](t, c.cards[0].root)
	names := make([]string, 0, len(ed.choices()))
	for _, it := range ed.choices() {
		names = append(names, it.value)
	}
	if !slices.Equal(names, []string{"kill", "workspace", "exec"}) {
		t.Fatalf("%q", names)
	}
}

// recorderShortcuts are an app's registered shortcuts: one the user
// binds, one the app holds itself.
const recorderShortcuts = `{"org.example.Recorder":[{"id":"start","description":"Start recording"},{"id":"held","description":"Push to talk","trigger":"Ctrl+Alt+P"}]}`

// registerAppShortcuts makes registered the shortcuts apps registered
// through lys-shell's portal, in a state directory of the test's own.
func registerAppShortcuts(t *testing.T, registered string) {
	t.Helper()
	state := t.TempDir()
	t.Setenv(xdg.StateHomeEnv, state)
	writeFile(t, filepath.Join(state, identity.Name, "portal-shortcuts.json"), registered)
}

func TestAnAppShortcutRecordedBecomesAGlobalBind(t *testing.T) {
	registerAppShortcuts(t, recorderShortcuts)
	k, w, _, files := wmKit(t, "binds:\n  - {chord: SUPER + Q, action: kill}\n")
	e := mustPartAt[*appShortcutsEditor](fieldControl(k, w, appShortcutsRow()).widget())
	if len(e.entries) != 2 || e.entries[0].recorder == nil || e.entries[1].recorder != nil {
		t.Fatalf("recorders %v: the configurable shortcut needs one, the app-held one none", e.entries)
	}
	rec := e.entries[0].recorder
	rec.StartRecording()
	rec.RecordPress(xkb.Keysym('R'), widget.ModSuper|widget.ModAlt)
	got := fileText(t, files.runtime)
	if !strings.Contains(got, "chord: SUPER + ALT + R") || !strings.Contains(got, "action: global org.example.Recorder:start") || !strings.Contains(got, "kill") {
		t.Fatalf("%q", got)
	}
	rec.StartRecording()
	rec.RecordPress(xkb.Keysym('T'), widget.ModSuper)
	got = fileText(t, files.runtime)
	if strings.Count(got, "global org.example.Recorder:start") != 1 || !strings.Contains(got, "SUPER + T") {
		t.Fatalf("rebinding kept the old bind: %q", got)
	}
	rec.StartRecording()
	rec.RecordPress(xkb.KeyBackSpace, 0)
	if got := fileText(t, files.runtime); strings.Contains(got, "global") {
		t.Fatalf("clearing left the bind: %q", got)
	}
}

func TestTheLauncherPageRecordsTheChordThatOpensIt(t *testing.T) {
	k, w, _, files := wmKit(t, "binds:\n  - {chord: SUPER + Space, action: global dev.stubbe.lys.shell:launcher}\n  - {chord: SUPER + Q, action: kill}\n")
	e := mustPartAt[*bindRecorders](fieldControl(k, w, launcherShortcutRow()).widget())
	chord := e.chords[0]
	rec := chord.recorder
	if rec.Accel() != "Super+space" || chord.clash.Visible() {
		t.Fatalf("the launcher's chord reads %q, clash shown %v", rec.Accel(), chord.clash.Visible())
	}
	rec.StartRecording()
	rec.RecordPress(xkb.Keysym('L'), widget.ModSuper)
	got := fileText(t, files.runtime)
	if strings.Count(got, "global dev.stubbe.lys.shell:launcher") != 1 || !strings.Contains(got, "SUPER + L") || strings.Contains(got, "Space") || !strings.Contains(got, "kill") {
		t.Fatalf("rebinding the launcher wrote %q", got)
	}
	rec.StartRecording()
	rec.RecordPress(xkb.Keysym('Q'), widget.ModSuper)
	e.refresh()
	if !chord.clash.Visible() || !strings.Contains(i18n.Unisolated(chord.clash.Text()), "Close window") {
		t.Fatalf("a chord another bind holds reads %v %q", chord.clash.Visible(), chord.clash.Text())
	}
	rec.StartRecording()
	rec.RecordPress(xkb.KeyBackSpace, 0)
	if got := fileText(t, files.runtime); strings.Contains(got, "launcher") || !strings.Contains(got, "kill") {
		t.Fatalf("unbinding the launcher wrote %q", got)
	}
}

func TestTheLauncherShortcutLinksToEveryShortcut(t *testing.T) {
	k, w, _, _ := wmKit(t, "")
	k.nav = layout(k.store.svc.Config(), bothParts)
	var opened []string
	k.openPage = func(id string) { opened = append(opened, id) }
	links := partsIn[*pageLinkRow](fieldControl(k, w, launcherShortcutRow()).widget())
	if len(links) != 1 {
		t.Fatalf("%d links beside the launcher's chord, want one", len(links))
	}
	links[0].root.ClickAt(widget.Point{})
	if !slices.Equal(opened, []string{wmBindsID}) {
		t.Errorf("opened %q", opened)
	}
	k.nav = nil
	if buttons := treetest.All[*widget.Button](fieldControl(k, w, launcherShortcutRow()).widget()); len(buttons) != 0 {
		t.Errorf("without the shortcuts page %d buttons remain", len(buttons))
	}
}

func TestTheLauncherPageOpensWithItsShortcut(t *testing.T) {
	rows := launcherPage(config.Defaults()).sections[0].rows
	if len(rows) == 0 || rows[0].key != launcherShortcutKey || !rows[0].wm || rows[0].path != bindsKey {
		t.Fatalf("the launcher page leads with %+v, not lys-wm's launcher bind", rows[0])
	}
	if launcherAction != "global dev.stubbe.lys.shell:launcher" {
		t.Fatalf("the launcher's bind action is %q", launcherAction)
	}
}

func TestALauncherKeyRecordsNoTap(t *testing.T) {
	const path = "launcher.keybindings"
	k := testKit(t, "launcher:\n  keybindings:\n    cancel: \"Control+q\"\n")
	c := mustPartAt[*launcherBindings](fieldControl(k, k.store, field(path, launcherKeysRow)).widget())
	i := slices.IndexFunc(config.LauncherDefaultKeybindings, func(b config.LauncherBinding) bool { return b.Action == "cancel" })
	rec := treetest.All[*widget.ShortcutRecorder](c.widget())[i]
	rec.StartRecording()
	rec.RecordPress(xkb.KeySuperL, 0)
	rec.RecordRelease(xkb.KeySuperL)
	if _, tapped := rec.Tap(); tapped || !rec.Recording() || rec.Accel() != "Ctrl+Q" {
		t.Fatalf("a tap on a launcher key: tap %v, recording %v, key %q", tapped, rec.Recording(), rec.Accel())
	}
	if got, _ := k.store.value(path).(map[string]any); got["cancel"] != "Control+q" {
		t.Fatalf("a tap on a launcher key wrote %v", got)
	}
	rec.RecordPress(xkb.Keysym('w'), widget.ModCtrl)
	if got, _ := k.store.value(path).(map[string]any); got["cancel"] != "Control+w" {
		t.Fatalf("a key after the refused tap wrote %v", got)
	}
}

// An action's white space collapses to single spaces with none at either
// end, and one that reads so already comes back as it is, unallocated:
// a bind list compares every bind's action with the built-in ones' each
// time it marks its cards (#577).
func TestAnActionsWhiteSpaceCollapses(t *testing.T) {
	for in, want := range map[string]string{
		"":                      "",
		"exec foot":             "exec foot",
		"  exec   foot ":        "exec foot",
		"exec\tfoot":            "exec foot",
		"exec\u00a0foot":        "exec foot",
		" ":                     "",
		"workspace 2":           "workspace 2",
		"exec foot\n":           "exec foot",
		"exec  foot --title  x": "exec foot --title x",
	} {
		if got := collapseSpaces(in); got != want {
			t.Errorf("collapseSpaces(%q) = %q, want %q", in, got, want)
		}
	}
	if !testbuild.AllocBudgetsHold {
		return
	}
	if n := testbuild.AllocsPerRun(100, func() { collapseSpaces("exec foot --title x") }); n != 0 {
		t.Errorf("a collapsed action allocated %v times, want none", n)
	}
}
