package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsapp"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/notes/notesapi"
)

// app is one of the apps that make up the session. Everything in the cmd of its
// component runs, and what the component's resources have is installed.
type app struct {
	component string
	// window is the program of its window and id its app_id, which is also the
	// name of its desktop entry; both are "" for an app without a window.
	window, id string
	// setUp puts what the app has from before the session on the disk, and usual
	// is part of each line that it logs of that. Both are empty for most.
	setUp func(d *desktop)
	usual []string
	// listens is the program that systemd starts when something connects to its
	// socket, "" for an app that the bus starts all of. In the session it runs
	// from the start, as there is no systemd.
	listens string
	// write has the user make something in the window, and returns it once
	// lysctl has it.
	write func(w *window) []made
}

// made is something that a user made in a window: its address, and what the
// window that opens it shows of it.
type made struct {
	address link.Address
	role    string
	shows   string
}

var apps = []app{
	{component: "accounts"},
	{component: "contacts", window: contactsapi.ClientProgram, id: contactsapi.AppID, write: writeContact},
	{component: "calendar", window: calendarapi.ClientProgram, id: calendarapi.AppID, write: writeEventAndTodo},
	{component: "notes", window: notesapi.ClientProgram, id: notesapi.AppID, write: writeNote},
	{
		component: "mail", window: mailapi.ClientProgram, id: mailapi.AppID, setUp: keepLetter, write: readLetter,
		usual: []string{"serving 1 accounts", "reconnecting in"},
	},
	{component: "agents", window: agentsapi.Program, id: agentsapp.AppID, setUp: setUpModel, listens: agentsapi.DaemonProgram, write: askAgent},
}

const (
	person = "ada lovelace"
	event  = "dentist"
	todo   = "water the plants"
	note   = "shopping list"
	line   = "milk and bread"

	dragSteps = 30
)

func TestTheAppsInOneSession(t *testing.T) {
	wltest.Headless(t)
	d := start(t)
	all := map[string][]made{}
	for _, a := range apps {
		if a.window == "" {
			continue
		}
		t.Run(a.component, func(t *testing.T) {
			d := d.in(t)
			d.lysctl("app", "start", a.id)
			w := d.opened(a)
			if w.Title == "" {
				t.Error("the window has no title")
			}
			w.readable()
			d.picture(a.component + "-empty")
			if out, err := exec.CommandContext(t.Context(), a.window).CombinedOutput(); err != nil {
				t.Fatalf("start %s again: %v\n%s", a.window, err, out)
			}
			if again := d.opened(a); again.ID != w.ID {
				t.Errorf("a second start opened the window %d beside %d", again.ID, w.ID)
			}
			all[a.component] = a.write(w)
			w.readable()
			w.selection()
			d.picture(a.component)
			w.close()
		})
	}
	d.restartServices()
	for _, a := range apps {
		for _, m := range all[a.component] {
			kind := string(m.address.Kind)
			open := func(d *desktop) { d.lysctl("file", "open", m.address.String()) }
			t.Run("open "+kind, func(t *testing.T) { asksForWindow(d.in(t), a, open, m.role, m.shows, "open-"+kind) })
		}
	}
	t.Run("another app begins an event", func(t *testing.T) {
		calendar := calendarapi.NewApp(d.bus.Conn(t))
		asksForWindow(d.in(t), appOf("calendar"), func(d *desktop) {
			if err := calendar.NewEvent(d.t.Context(), calendarapi.Draft{}, ""); err != nil {
				d.t.Fatal(err)
			}
		}, "entry", "Title", "begin-event")
	})
	t.Run("a mention shows the person", func(t *testing.T) { mentionShowsThePerson(d.in(t), addressOf(t, all, link.Contact)) })
	t.Run("a todo is dragged into a note", func(t *testing.T) { todoIsDraggedIntoANote(d.in(t), addressOf(t, all, link.Todo)) })
	t.Run("a message is dragged onto a day", func(t *testing.T) { letterIsDraggedOntoADay(d.in(t), addressOf(t, all, link.Message)) })
	for program, said := range d.said() {
		t.Errorf("%s said:\n%s", program, said)
	}
	d.stopListening()
	d.bus.Stop(t)
	waittest.UntilShowingSlow(t, func() bool { return len(d.running()) == 0 }, "every program to end with the session", d.stuck)
}

// stuck has every program that runs say where it is, and end.
func (d *desktop) stuck() string {
	running := d.running()
	for pid := range running {
		_ = syscall.Kill(pid, syscall.SIGQUIT)
	}
	waittest.UntilSlow(d.t, func() bool { return len(d.running()) == 0 }, "the programs to say where they are")
	return fmt.Sprintf("%v\n%s", running, d.said())
}

// asksForWindow has ask show the thing of role and name in the window of a, which
// first is not open and then is, with nothing pressed in it either time.
func asksForWindow(d *desktop, a app, ask func(*desktop), role, name, picture string) {
	d.t.Helper()
	for _, before := range []func(){func() {}, func() { d.begin(a.component) }} {
		before()
		ask(d)
		w := d.opened(a)
		w.find(role, name)
		d.picture(picture)
		w.close()
	}
}

func appOf(component string) app {
	return apps[slices.IndexFunc(apps, func(a app) bool { return a.component == component })]
}

// addressOf is the one thing of kind that was made.
func addressOf(t *testing.T, all map[string][]made, kind link.Kind) link.Address {
	t.Helper()
	for _, of := range all {
		for _, m := range of {
			if m.address.Kind == kind {
				return m.address
			}
		}
	}
	t.Fatalf("no %s was made", kind)
	return link.Address{}
}

// listed is what lysctl lists by args.
func listed[T any](w *window, args ...string) []T {
	w.d.t.Helper()
	var out []T
	if err := json.Unmarshal([]byte(w.d.lysctl(append(args, "--json")...)), &out); err != nil {
		w.d.t.Fatal(err)
	}
	return out
}

func writeContact(w *window) []made {
	w.combo(evdev.KeyN)
	w.find("entry", "First name")
	given, family, _ := strings.Cut(person, " ")
	w.typeText(given + "\t" + family)
	w.click("push button", "Add")
	type contact struct{ ID, Name string }
	var got []contact
	w.d.until(func() bool { got = listed[contact](w, "contact", "list"); return len(got) > 0 }, "the contact in lysctl", w.tree)
	if len(got) != 1 || got[0].Name != person {
		w.d.t.Fatalf("lysctl lists the contacts %+v, want %q", got, person)
	}
	return []made{{address: link.Address{Kind: link.Contact, ID: got[0].ID}, role: "push button", shows: "Edit Name, " + person}}
}

type summary struct{ UID, Summary string }

func writeEventAndTodo(w *window) []made {
	w.combo(evdev.KeyN)
	w.find("entry", "Title")
	w.typeText(event + " tomorrow")
	w.d.picture("calendar-event")
	w.tap(evdev.KeyEnter)
	var events, todos []summary
	w.d.until(func() bool { events = listed[summary](w, "calendar", "events"); return len(events) > 0 }, "the event in lysctl", w.tree)
	if len(events) != 1 || events[0].Summary != event {
		w.d.t.Errorf("lysctl lists the events %+v, want %q", events, event)
	}
	w.tap(evdev.Key7)
	w.click("entry", "Add")
	w.typeText(todo)
	w.tap(evdev.KeyEnter)
	w.d.until(func() bool { todos = listed[summary](w, "todo", "list"); return len(todos) > 0 }, "the todo in lysctl", w.tree)
	if len(todos) != 1 || todos[0].Summary != todo {
		w.d.t.Errorf("lysctl lists the todos %+v, want %q", todos, todo)
	}
	w.find(anything, todo)
	w.d.picture("calendar-todos")
	w.click("toggle button", "Board")
	w.find("list", "")
	w.d.picture("calendar-board")
	w.click("toggle button", "List")
	return []made{
		{address: link.Address{Kind: link.Event, ID: events[0].UID}, role: "entry", shows: "Title"},
		{address: link.Address{Kind: link.Todo, ID: todos[0].UID}, role: "entry", shows: "Title"},
	}
}

func writeNote(w *window) []made {
	w.combo(evdev.KeyN)
	w.find("text frame", "Text of the note")
	w.typeText(note)
	w.tap(evdev.KeyEnter)
	w.typeText(line)
	got := w.onDisk(line)
	if got.Title != note || filepath.Ext(got.Path) != ".md" {
		w.d.t.Errorf("lysctl lists the note %+v, want %q in a Markdown file", got, note)
	}
	return []made{{address: link.Address{Kind: link.Note, ID: got.ID}, role: "text frame", shows: "Text of the note"}}
}

type noteFile struct{ ID, Path, Title string }

// onDisk waits for the note that has text in its file.
func (w *window) onDisk(text string) (found noteFile) {
	w.d.t.Helper()
	files := map[string]string{}
	w.d.until(func() bool {
		for _, n := range listed[noteFile](w, "note", "list") {
			raw, err := os.ReadFile(n.Path)
			if err != nil {
				w.d.t.Fatal(err)
			}
			files[n.Path] = string(raw)
			if strings.Contains(string(raw), text) {
				found = n
				return true
			}
		}
		return false
	}, "a note on the disk with "+text, func() string { return fmt.Sprintf("the notes are %q\n%s", files, w.tree()) })
	return found
}

// begin opens a and returns its window.
func (d *desktop) begin(component string) *window {
	d.t.Helper()
	a := appOf(component)
	d.lysctl("app", "start", a.id)
	return d.opened(a)
}

func mentionShowsThePerson(d *desktop, who link.Address) {
	given, _, _ := strings.Cut(person, " ")
	w := d.begin("notes")
	w.combo(evdev.KeyN)
	w.find("text frame", "Text of the note")
	w.typeText("@" + given)
	w.find(anything, person)
	d.picture("mention")
	w.tap(evdev.KeyEnter)
	d.picture("mentioned")
	w.onDisk(who.String())
	w.comboShift(evdev.KeyI)
	w.find("push button", "Open in Contacts")
	d.picture("person")
	w.close()
}

func todoIsDraggedIntoANote(d *desktop, dragged link.Address) {
	notes := d.begin("notes")
	notes.combo(evdev.KeyN)
	notes.find("text frame", "Text of the note")
	calendar := d.begin("calendar")
	from := calendar.at(calendar.find(anything, todo))
	to := notes.at(notes.find("text frame", "Text of the note"))
	if err := d.seat.DragTo(from.X, from.Y, to.X, to.Y, dragSteps); err != nil {
		d.t.Fatal(err)
	}
	d.picture("dragged")
	notes.onDisk(dragged.String())
	calendar.close()
	notes.close()
}

// restartServices ends every program that runs, as a new session finds none. The
// accounts end last, which the others have the bus start.
func (d *desktop) restartServices() {
	d.t.Helper()
	d.stopListening()
	d.end(func(program string) bool { return program != accountsapi.Program })
	d.end(func(string) bool { return true })
	d.listen()
}

// end ends the programs that which picks.
func (d *desktop) end(which func(program string) bool) {
	d.t.Helper()
	picked := func() map[int]string {
		running := d.running()
		maps.DeleteFunc(running, func(_ int, program string) bool { return !which(program) })
		return running
	}
	for pid, program := range picked() {
		if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
			d.t.Fatalf("end %s: %v", program, err)
		}
	}
	d.until(func() bool { return len(picked()) == 0 }, "the services to end", func() string { return strings.Join(slices.Collect(maps.Values(picked())), " ") })
}
