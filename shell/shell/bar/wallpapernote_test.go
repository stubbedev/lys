package bar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/wallnote"
	"github.com/stubbedev/lys/shell/service/wallnote/wallnotetest"
	"github.com/stubbedev/lys/ui/widget"
)

const packing = `# Packing for the hut

The train leaves at **13:12**, platform 4.

- [x] Skis and skins
- [ ] Stove and gas
- [ ] Map of the ridge

Key: ask [Noor](lys:contact/noor).
`

// noteWindow is the small window of a note, which says what it was asked for.
type noteWindow chan notesapi.ID

func (o noteWindow) OpenSmall(_ context.Context, id notesapi.ID, _ string) error {
	o <- id
	return nil
}

// withNote has the note id of text on the wallpaper of ctx.
func withNote(t *testing.T, ctx *ModuleContext, id notesapi.ID, text string) *wallnotetest.Notes {
	t.Helper()
	notes := wallnotetest.New(t)
	notes.Put(id, text)
	ctx.WallNote = notes.Follow(t, func(notesapi.Renamed) {})
	ctx.WallNote.Choose(id)
	wallnotetest.Await(t, ctx.WallNote, wallnote.There)
	return notes
}

func TestTheNoteOnTheWallpaperOpensInNotes(t *testing.T) {
	ctx := calendarContext(t, nil)
	opened := make(noteWindow, 1)
	ctx.NoteWindow, ctx.Clock = opened, fakeWallAt(march10)
	withNote(t, &ctx, "Packing.md", packing)
	w := onLoopOf(ctx, func() *dayWidgets { return widgetsOf(ctx, config.WallpaperNote) })
	if said := treetest.Labels(w); !slices.Contains(said, "Packing for the hut") {
		t.Errorf("the wallpaper says %q", said)
	}
	doOnLoopOf(ctx, func() { buttonNamed(t, w, shelllocale.T("wallpaper-note-open")).OnClick() })
	if id := waittest.For(t, opened, "the window of the note"); id != "Packing.md" {
		t.Errorf("a press opened %q", id)
	}
}

func TestADeletedNoteOffersAnother(t *testing.T) {
	ctx := calendarContext(t, nil)
	ctx.Clock = fakeWallAt(march10)
	var ran []rowid.ID
	ctx.RunRow = func(id rowid.ID) { ran = append(ran, id) }
	notes := withNote(t, &ctx, "Packing.md", packing)
	if _, err := notes.Delete(t.Context(), []notesapi.ID{"Packing.md"}); err != nil {
		t.Fatal(err)
	}
	wallnotetest.Await(t, ctx.WallNote, wallnote.Deleted)
	w := onLoopOf(ctx, func() *dayWidgets { return widgetsOf(ctx, config.WallpaperNote) })
	if said := treetest.Labels(w); !slices.Contains(said, shelllocale.T("wallpaper-note-deleted")) || !slices.Contains(said, "Packing") {
		t.Errorf("the wallpaper says %q", said)
	}
	doOnLoopOf(ctx, func() { buttonNamed(t, w, shelllocale.T("wallpaper-note-choose")).OnClick() })
	if want := []rowid.ID{rowid.New(config.SearchNotes, rowid.NoteOnWallpaper)}; !slices.Equal(ran, want) {
		t.Errorf("choosing another ran %q, want %q", ran, want)
	}
}

func buttonNamed(t *testing.T, w widget.Widget, name string) *widget.Button {
	t.Helper()
	for _, b := range treetest.All[*widget.Button](w) {
		if widget.Describe(b).Name == name {
			return b
		}
	}
	t.Fatalf("no button is named %q", name)
	return nil
}

func TestTheWallpapersNoteIsKeptInTheConfig(t *testing.T) {
	cfg := config.Defaults()
	var refused error
	wall := noteWall{current: func() *config.Config { return cfg }, write: func(changes []config.Change, done func(error)) {
		for _, c := range changes {
			v, set := c.To(cfg)
			switch {
			case refused != nil || !set:
			case c.Path == config.WallpaperWidgetNotePath:
				cfg.Wallpaper.Widgets.Note = v.(string)
			case c.Path == config.WallpaperWidgetsPath:
				var show []config.WallpaperWidget
				for _, name := range v.([]any) {
					show = append(show, config.WallpaperWidget(name.(string)))
				}
				cfg.Wallpaper.Widgets.Show = show
			}
		}
		done(refused)
	}}
	cfg.Wallpaper.Widgets.Show = []config.WallpaperWidget{config.WallpaperAgenda}
	for _, id := range []notesapi.ID{"Packing.md", "Skis.md"} {
		if err := wall.Put(t.Context(), id); err != nil || wall.Shown() != id {
			t.Fatalf("the wallpaper has %q, %v, want %q", wall.Shown(), err, id)
		}
	}
	if show := cfg.Wallpaper.Widgets.Show; !slices.Equal(show, []config.WallpaperWidget{config.WallpaperAgenda, config.WallpaperNote}) {
		t.Errorf("the widgets are %q", show)
	}
	if _, set := renamedOnWall(notesapi.Renamed{From: "Packing.md", To: "Trips/Packing.md"}).To(cfg); set {
		t.Error("the new name of a note that is not on the wallpaper is kept")
	}
	if to, set := renamedOnWall(notesapi.Renamed{From: "Skis.md", To: "Trips/Skis.md"}).To(cfg); !set || to != "Trips/Skis.md" {
		t.Errorf("the new name is kept as %v, %v", to, set)
	}
	if err := wall.TakeOff(t.Context()); err != nil || wall.Shown() != "" || !slices.Equal(cfg.Wallpaper.Widgets.Show, []config.WallpaperWidget{config.WallpaperAgenda}) {
		t.Errorf("after it was taken off: %+v, %v", cfg.Wallpaper.Widgets, err)
	}
	refused = errors.New("read-only")
	if err := wall.Put(t.Context(), "Skis.md"); !errors.Is(err, refused) {
		t.Errorf("a config that refuses gave %v", err)
	}
}

func TestALongNoteEndsOnTheScreen(t *testing.T) {
	ctx := pictured(t, config.AppearanceDark)
	withNote(t, &ctx, "Packing.md", packing+strings.Repeat("\nAnother thing to take along.\n", 200))
	doOnLoopOf(ctx, func() {
		w := &dayWidgetsWindow{scroll: wallScroll(widgetsOf(ctx, config.WallpaperNote)), place: dayWidgetsPlace{inset: 24}}
		ctx.Theme.Attach(w.scroll)
		high := func(room int) int {
			w.room = room
			w.fit()
			size := widget.Size{}
			for range 4 {
				size = widget.SizeWithin(w.scroll, widget.Size{W: 400, H: 10000})
				widget.ArrangeOwn(w.scroll, render.Rect{W: size.W, H: size.H})
			}
			return size.H
		}
		card := high(2000)
		if most := int(noteTextMaxRem*styling.RemBase) + 120; card <= 120 || card > most {
			t.Errorf("the card is %d high, want at most %d", card, most)
		}
		if got := high(0); got != card {
			t.Errorf("on a screen of unknown height the card is %d high, want %d", got, card)
		}
		if got := high(200); got != 152 {
			t.Errorf("on a screen of 200 the widgets are %d high, want 152", got)
		}
	})
}
