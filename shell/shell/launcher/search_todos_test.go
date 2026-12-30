package launcher

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// keptTodos are todos that nothing changes.
type keptTodos struct {
	search.TodoStore
	agenda.Todos
}

func (k keptTodos) OpenTodos(context.Context, calendarapi.CalendarID) ([]calendarapi.Task, error) {
	return k.Open, nil
}

type spokenTodos struct{ wording.Words }

func (spokenTodos) Priority(int64) string { return "High" }

// previews waits for the pane to show the selected row, called title.
func (h *panelHarness) previews(p *panel, title string) {
	h.t.Helper()
	if n := len(h.timers); n > 0 {
		h.timers[n-1].fn()
	}
	pane := p.v.pane
	h.until("the preview of "+title, func() bool {
		return len(p.v.list.waiting) == 0 && (pane.title.Text() == title || pane.summary.box.Visible() && pane.summary.title.Text() == title)
	})
}

func TestThePanelFindsAndReadsTodos(t *testing.T) {
	useBundledIcons(t)
	h := newPanelHarness(t)
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	h.cfg.Launcher.Search.Providers = []config.LauncherSearchProvider{config.SearchTodos}
	now := func() time.Time { return time.Date(2027, 3, 11, 10, 0, 0, 0, time.UTC) }
	todo := func(entry int64, name string, list calendarapi.CalendarID, due calendarapi.Moment) calendarapi.Task {
		return calendarapi.Task{Key: calendarapi.Key{Entry: entry}, List: list, Todo: calendarapi.Todo{Summary: name, Due: due}}
	}
	day := func(d int) calendarapi.Moment { return calendarapi.DayOf(now().AddDate(0, 0, d)) }
	kept := keptTodos{
		Lists: []calendarapi.Calendar{{ID: "home", Look: calendarapi.Look{Name: "Home", Color: "#26a269"}}, {ID: "work", Look: calendarapi.Look{Name: "Work", Color: "#3584e4"}}},
		Open: []calendarapi.Task{
			todo(1, "Water the plants", "home", calendarapi.Moment{}), todo(2, "Book the train to Berlin", "work", day(1)),
			todo(3, "Pay the rent", "home", day(-1)), todo(4, "Return the library books", "home", calendarapi.At(now().Add(7*time.Hour))),
		},
	}
	train := &kept.Open[1]
	train.UID, train.Parts, train.PartsDone, train.Todo.Categories = "train", 3, 1, []string{"trip"}
	train.Todo.Location, train.Todo.Priority, train.Todo.Description = "Main Station", 1, "Window seat, and a table where there is one."
	for i, name := range []string{"Renew the rail card", "Ask Ana for the hotel"} {
		part := todo(int64(5+i), name, "work", calendarapi.Moment{})
		part.Parent = train.UID
		kept.Open = append(kept.Open, part)
	}
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Now = now
		d.Todos = &search.TodoDeps{
			Store: kept, Known: func() agenda.Todos { return kept.Todos }, Reader: quickadd.For("en"),
			Words: spokenTodos{wording.Words{Names: barview.ClockNames(shelllocale.Desktop()), Zone: time.UTC, Now: now}},
		}
		return d
	}
	p, _ := h.openPanel()
	data := make([]byte, render.Stride(renderW)*renderH)
	h.typed(p, "the")
	h.until("the todos, the one that is late first", func() bool { return p.selectedTitle() == "Pay the rent" })
	h.previews(p, "Pay the rent")
	paintPanel(p, data)
	savePanel(t, data, "todos")
	h.typed(p, "train")
	h.until("the todo", func() bool { return p.selectedTitle() == "Book the train to Berlin" })
	h.waitTitles(p, "Book the train to Berlin")
	h.previews(p, "Book the train to Berlin")
	paintPanel(p, data)
	savePanel(t, data, "todos-preview")
	h.typed(p, "station")
	h.waitTitles(p, "Book the train to Berlin")
	h.previews(p, "Book the train to Berlin")
	paintPanel(p, data)
	if got := p.v.list.shown[1].(*searchRow).subtitle; got.Text() != "Tomorrow · Work · Station" || !strings.HasSuffix(got.Markup(), ">Station</span>") {
		t.Errorf("found by its place the row says %q", got.Markup())
	}
	savePanel(t, data, "todos-beside")
	h.typed(p, "todo call Ana tomorrow 9:00 !high #work")
	h.waitTitles(p, shelllocale.T("launcher-todo-add"))
	h.until("its icon", func() bool { return len(p.v.list.waiting) == 0 })
	paintPanel(p, data)
	savePanel(t, data, "todos-add")
}
