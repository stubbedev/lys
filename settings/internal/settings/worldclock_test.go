package settings

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAWorldClockFormatReadsAsClocksAndWritesBack(t *testing.T) {
	for _, s := range []string{
		"{{ tz('UTC', '%H:%M %Z') }}",
		"NYC {{ tz('America/New_York', '%H:%M') }}  TYO {{ tz('Asia/Tokyo', '%H:%M') }}",
		`{{ tz("Europe/London", "%H o'clock") }} !`,
		"",
	} {
		w, ok := parseWorldClocks(s)
		if !ok {
			t.Fatalf("%q does not read as clocks", s)
		}
		back, err := w.String()
		if err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		again, _ := parseWorldClocks(back)
		if !slices.Equal(again.clocks, w.clocks) || again.after != w.after {
			t.Errorf("%q came back as %q", s, back)
		}
	}
	w, _ := parseWorldClocks("NYC {{ tz('America/New_York', '%H:%M') }}  TYO {{tz(\"Asia/Tokyo\",'%H')}}")
	want := []zoneClock{{"NYC ", "America/New_York", "%H:%M"}, {"  TYO ", "Asia/Tokyo", "%H"}}
	if !slices.Equal(w.clocks, want) {
		t.Errorf("clocks %+v, want %+v", w.clocks, want)
	}
	for _, s := range []string{"{{ tz('UTC', '%H') }} {{ now }}", "{% if x %}{{ tz('UTC', '%H') }}{% endif %}"} {
		if _, ok := parseWorldClocks(s); ok {
			t.Errorf("%q, a template with more than clocks, read as clocks", s)
		}
	}
	if _, err := (worldClocks{clocks: []zoneClock{{zone: "UTC", layout: `it's "now"`}}}).String(); err == nil {
		t.Error("a format holding both quotes was written")
	}
}

func TestAWorldClockRendersEachZone(t *testing.T) {
	at := time.Date(2026, time.March, 14, 15, 9, 0, 0, time.UTC)
	w, _ := parseWorldClocks("UTC {{ tz('UTC', '%H:%M') }} TYO {{ tz('Asia/Tokyo', '%H:%M') }}")
	if got, err := w.render(at); err != nil || got != "UTC 15:09 TYO 00:09" {
		t.Fatalf("%q, %v", got, err)
	}
	w, _ = parseWorldClocks("{{ tz('Nowhere/Atlantis', '%H') }}")
	if _, err := w.render(at); err == nil || !strings.Contains(err.Error(), "Nowhere/Atlantis") {
		t.Errorf("an unknown zone rendered: %v", err)
	}
}

func TestTheTimeZonesAreTheSystemTable(t *testing.T) {
	h := fakeHost(t, nil)
	put(t, h.path("usr/share/zoneinfo/zone1970.tab"), "# comment\nJP\t+353916+1394441\tAsia/Tokyo\nUS\t+404251-0740023\tAmerica/New_York\tEastern\n")
	if got := values(h.timeZones(time.Now())); !slices.Equal(got, []string{"Local", "UTC", "America/New_York", "Asia/Tokyo"}) {
		t.Fatalf("%q", got)
	}
	if got := values(fakeHost(t, nil).timeZones(time.Now())); !slices.Equal(got, []string{"Local", "UTC"}) {
		t.Fatalf("without a table: %q", got)
	}
}

func TestAZonesOffsetIsTheOneInForceAtTheTimeGiven(t *testing.T) {
	winter := timezoneChoices([]string{"America/New_York"}, time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC))
	summer := timezoneChoices([]string{"America/New_York"}, time.Date(2026, time.July, 15, 12, 0, 0, 0, time.UTC))
	if winter[0].label == summer[0].label || !strings.Contains(winter[0].label, "-05") || !strings.Contains(summer[0].label, "-04") {
		t.Fatalf("New York reads %q in January and %q in July", winter[0].label, summer[0].label)
	}
}

func TestTheWorldClockIsEditedAsCards(t *testing.T) {
	k := testKit(t, "modules:\n  world-clock:\n    format: \"NYC {{ tz('America/New_York', '%H:%M') }}\"\n")
	e := mustPartAt[*worldClockEditor](fieldControl(k, k.store, field(worldClockPath, worldClockRow)).widget())
	if len(e.cards.cards) != 1 || e.notice.Visible() || e.raw.root.Visible() {
		t.Fatalf("%d cards, notice %v, raw %v", len(e.cards.cards), e.notice.Visible(), e.raw.root.Visible())
	}
	e.cards.local = append(e.cards.local, e.cards.spec.blank())
	e.cards.commit()
	if v := k.store.value(worldClockPath); v != "NYC {{ tz('America/New_York', '%H:%M') }} {{ tz('UTC', '%H:%M') }}" {
		t.Fatalf("adding a clock stored %v", v)
	}
	if want := formatSampleTime.UTC().Format("15:04"); !strings.Contains(e.preview.Text(), "NYC ") || !strings.Contains(e.preview.Text(), want) {
		t.Errorf("preview %q", e.preview.Text())
	}
	if err := k.store.set(worldClockPath, "{{ tz('UTC', '%H') }}{% if true %}!{% endif %}"); err != nil {
		t.Fatal(err)
	}
	e.refresh()
	if !e.notice.Visible() || e.cards.root.Visible() || !e.raw.root.Visible() {
		t.Errorf("a template with more than clocks shows notice %v, cards %v, raw %v", e.notice.Visible(), e.cards.root.Visible(), e.raw.root.Visible())
	}
}

// A clock's card holds its time as parts alone, the zone's abbreviation
// among them by name: the one preview and Edit as text are the whole
// format's, under the cards, and the add button ends the cards in the
// control column, as a format editor's ends its parts.
func TestAWorldClockCardHoldsItsTimeAsNamedPartsAlone(t *testing.T) {
	k := testKit(t, "modules:\n  world-clock:\n    format: \"{{ tz('UTC', '%H:%M %Z') }}\"\n")
	e := mustPartAt[*worldClockEditor](fieldControl(k, k.store, field(worldClockPath, worldClockRow)).widget())
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(e.widget(), false)
	styledLayOut(k, root, 900)
	var previews, toggles int
	walkOwn(e.widget(), func(w widget.Widget) {
		if !shown(w) {
			return
		}
		switch behind(w).(type) {
		case *formatPreview:
			previews++
		case *modeToggle:
			toggles++
		}
	})
	if previews != 1 || toggles != 1 {
		t.Errorf("the world clock shows %d previews and %d Edit as text toggles, want one of each", previews, toggles)
	}
	parts, ok := partAt[*formatParts](e.cards.cards[0].controls[2].widget())
	if !ok {
		t.Fatalf("the time format is a %T, not parts", e.cards.cards[0].controls[2])
	}
	want := []segment{{token: "%H"}, {text: ":"}, {token: "%M"}, {text: " "}, {token: "%Z"}}
	if !slices.Equal(parts.segs, want) {
		t.Fatalf("%%H:%%M %%Z reads as %+v, want %+v", parts.segs, want)
	}
	if got := parts.chipText(parts.segs[4]); got != locale.T().Get("settings-world-clock-zone-name") {
		t.Errorf("the zone abbreviation reads %q", got)
	}
	add := e.cards.end.add
	if card := e.cards.cards[0].root.Bounds(); add.Bounds().X != card.X {
		t.Errorf("the add button starts at x %d, the card at %d", add.Bounds().X, card.X)
	}
}

// An emptied World Clock says its list is empty, as an emptied format
// says its parts are, and shows no preview of nothing.
func TestAnEmptiedWorldClockSaysSoAndPreviewsNothing(t *testing.T) {
	k := testKit(t, "modules:\n  world-clock:\n    format: \"{{ tz('UTC', '%H:%M') }}\"\n")
	e := mustPartAt[*worldClockEditor](fieldControl(k, k.store, field(worldClockPath, worldClockRow)).widget())
	if !e.preview.root.Visible() || e.cards.end.empty.Visible() {
		t.Fatalf("with a clock the preview shows %v and the empty line %v", e.preview.root.Visible(), e.cards.end.empty.Visible())
	}
	e.cards.removeItem(0)
	if e.preview.root.Visible() || !e.cards.end.empty.Visible() {
		t.Errorf("emptied, the preview shows %v and the empty line %v", e.preview.root.Visible(), e.cards.end.empty.Visible())
	}
}

// A first clock starts with no text ahead of it, so the preview and the
// bar read "Preview: 09:41", not with a space before the time; a later
// one is set apart from the one before. Each card's fields share one
// column, the text before saying what it is for while empty.
func TestAFirstWorldClockStartsFlushAndItsFieldsShareAColumn(t *testing.T) {
	k := testKit(t, "modules:\n  world-clock:\n    format: \"\"\n")
	e := mustPartAt[*worldClockEditor](fieldControl(k, k.store, field(worldClockPath, worldClockRow)).widget())
	e.cards.end.add.OnClick()
	if v := k.store.value(worldClockPath); v != "{{ tz('UTC', '%H:%M') }}" {
		t.Fatalf("a first clock stored %q", v)
	}
	if want := locale.T().Get("settings-format-preview", i18n.Str("text", formatSampleTime.UTC().Format("15:04"))); e.preview.Text() != want {
		t.Errorf("the preview reads %q, want %q", e.preview.Text(), want)
	}
	e.cards.end.add.OnClick()
	if v := k.store.value(worldClockPath); v != "{{ tz('UTC', '%H:%M') }} {{ tz('UTC', '%H:%M') }}" {
		t.Fatalf("a second clock stored %q", v)
	}
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(e.widget(), false)
	styledLayOut(k, root, 900)
	card := e.cards.cards[0]
	var xs []int
	for _, c := range card.controls {
		xs = append(xs, boundsOf(c.widget()).X)
	}
	if xs[0] != xs[1] || xs[1] != xs[2] {
		t.Errorf("the zone, text before and time start at x %v, not in one column", xs)
	}
	before, ok := partAt[*liveText](card.controls[1].widget())
	if !ok || before.root.Placeholder() != locale.T().Get("settings-world-clock-before-placeholder") {
		t.Errorf("the text before is a %T with placeholder %q", card.controls[1], before.root.Placeholder())
	}
}
