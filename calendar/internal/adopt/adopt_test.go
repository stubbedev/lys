package adopt

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

var now = time.Date(2026, 6, 5, 9, 0, 0, 0, time.UTC)

type marks map[string]bool

func (m marks) Marked(_ context.Context, folder string) (bool, error) { return m[folder], nil }

func (m marks) Mark(_ context.Context, folder string) error {
	m[folder] = true
	return nil
}

func adopter(t *testing.T, home string) (Adopter, *service.Service) {
	t.Helper()
	s := calendartest.New(t, now, calendartest.Silent{})
	return Adopter{To: s, Marks: marks{}, Home: home, Now: func() time.Time { return now }, Untitled: "Reminder"}, s
}

// folders are the folders that are calendars, with their colours.
func folders(t *testing.T, s *service.Service) map[string]calendarapi.Calendar {
	t.Helper()
	all, err := s.Calendars(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]calendarapi.Calendar{}
	for _, c := range all {
		if c.Kind == calendarapi.Folder {
			out[c.Place] = c
		}
	}
	return out
}

func entry(path, color string) any { return map[string]any{"path": path, "color": color} }

func TestTheFoldersOfTheShellAreCalendars(t *testing.T) {
	home := t.TempDir()
	work, own := filepath.Join(home, "work"), filepath.Join(home, "home")
	for _, dir := range []string{work, own} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	a, s := adopter(t, home)
	value := []any{entry("~/work", "#112233"), entry(own, "blue"), map[string]any{"path": own}}
	if err := a.Folders(t.Context(), value); err != nil {
		t.Fatal(err)
	}
	got := folders(t, s)
	if len(got) != 2 || got[work].Look.Name != "work" || got[work].Look.Color != "#112233" || !strings.HasPrefix(got[own].Look.Color, "#") {
		t.Fatalf("there are %+v", got)
	}
	if _, err := s.RemoveCalendar(t.Context(), got[work].ID, calendarapi.Own); err != nil {
		t.Fatal(err)
	}
	if err := a.Folders(t.Context(), value); err != nil || len(folders(t, s)) != 1 {
		t.Errorf("a calendar the user removed is back: %+v, %v", folders(t, s), err)
	}
}

func TestAFolderThatIsNotThereIsSaidAndTriedAgain(t *testing.T) {
	home := t.TempDir()
	a, s := adopter(t, home)
	later, there := filepath.Join(home, "later"), filepath.Join(home, "there")
	if err := os.Mkdir(there, 0o700); err != nil {
		t.Fatal(err)
	}
	value := []any{entry(later, ""), map[string]any{"color": "blue"}, entry(there, "")}
	if err := a.Folders(t.Context(), value); err == nil || !strings.Contains(err.Error(), later) || !strings.Contains(err.Error(), "[1] has no path") {
		t.Errorf("said %v", err)
	}
	if got := folders(t, s); len(got) != 1 || got[there].ID == "" {
		t.Fatalf("there are %+v", got)
	}
	if err := os.Mkdir(later, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := a.Folders(t.Context(), value[:1]); err != nil || len(folders(t, s)) != 2 {
		t.Errorf("there are %+v, %v", folders(t, s), err)
	}
	if err := a.Folders(t.Context(), "work"); err == nil {
		t.Error("calendars that are no list were read")
	}
}

func write(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reminders.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func todos(t *testing.T, s *service.Service) []string {
	t.Helper()
	open, err := s.OpenTodos(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(open))
	for i, task := range open {
		out[i] = task.Todo.Summary + " " + task.Todo.Due.In(time.UTC).Format(time.DateTime) + " " + task.Todo.Alarms[0].At.In(time.UTC).Format(time.TimeOnly)
	}
	slices.Sort(out)
	return out
}

func TestTheRemindersOfTheShellAreTodosOnce(t *testing.T) {
	const text = `{"version":1,"reminders":[
		{"label":"call bank","started":"2026-06-05T08:00:00Z","at":"2026-06-05T13:00:00.5+02:00"},
		{"label":"","started":"2026-06-05T07:00:00Z","at":"2026-06-05T08:30:00Z"}]}`
	a, s := adopter(t, t.TempDir())
	want := []string{"Reminder 2026-06-05 08:30:00 09:00:01", "call bank 2026-06-05 11:00:00 11:00:00"}
	for _, round := range []string{"at first", "after a crash before the file was deleted"} {
		path := write(t, text)
		if err := a.Reminders(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		if got := todos(t, s); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", round, got, want)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s: the file is still there: %v", round, err)
		}
	}
}

func TestATodoThatIsDoneStaysDoneWhenAShellThatStillRunsWritesTheFileAgain(t *testing.T) {
	const bank = `{"label":"call bank","at":"2026-06-05T13:00:00.5+02:00"}`
	a, s := adopter(t, t.TempDir())
	if err := a.Reminders(t.Context(), write(t, `{"version":1,"reminders":[`+bank+`]}`)); err != nil {
		t.Fatal(err)
	}
	open, err := s.OpenTodos(t.Context(), "")
	if err != nil || len(open) != 1 {
		t.Fatalf("there are %+v, %v", open, err)
	}
	if _, err := s.SetDone(t.Context(), []calendarapi.Key{open[0].Key}, true); err != nil {
		t.Fatal(err)
	}
	const later = `{"label":"call bank","at":"2026-06-05T14:00:00+02:00"}`
	if err := a.Reminders(t.Context(), write(t, `{"version":1,"reminders":[`+bank+`,`+later+`]}`)); err != nil {
		t.Fatal(err)
	}
	if got, want := todos(t, s), []string{"call bank 2026-06-05 12:00:00 12:00:00"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

var errNoRoom = errors.New("no room")

// fails is a step that fails the nth time, counted from 1.
type fails struct{ nth, seen int }

func (f *fails) step() error {
	f.seen++
	if f.seen == f.nth {
		return errNoRoom
	}
	return nil
}

type fullCalendars struct {
	*service.Service
	*fails
}

func (f fullCalendars) AddTodo(ctx context.Context, at calendarapi.Place, todo calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error) {
	if err := f.step(); err != nil {
		return calendarapi.Changed{}, err
	}
	return f.Service.AddTodo(ctx, at, todo, r)
}

type fullMarks struct {
	marks
	*fails
}

func (f fullMarks) Mark(ctx context.Context, what string) error {
	if err := f.step(); err != nil {
		return err
	}
	return f.marks.Mark(ctx, what)
}

func TestRemindersThatAreTakenOverHalfwayAreFinishedNextTime(t *testing.T) {
	const text = `{"version":1,"reminders":[
		{"label":"first","at":"2026-06-05T11:00:00Z"},{"label":"second","at":"2026-06-05T12:00:00Z"}]}`
	want := []string{"first 2026-06-05 11:00:00 11:00:00", "second 2026-06-05 12:00:00 12:00:00"}
	for name, breaks := range map[string]func(a *Adopter, s *service.Service){
		"adding the second":      func(a *Adopter, s *service.Service) { a.To = fullCalendars{s, &fails{nth: 2}} },
		"remembering the first":  func(a *Adopter, _ *service.Service) { a.Marks = fullMarks{marks{}, &fails{nth: 1}} },
		"remembering the second": func(a *Adopter, _ *service.Service) { a.Marks = fullMarks{marks{}, &fails{nth: 2}} },
	} {
		t.Run(name, func(t *testing.T) {
			a, s := adopter(t, t.TempDir())
			breaks(&a, s)
			path := write(t, text)
			if err := a.Reminders(t.Context(), path); !errors.Is(err, errNoRoom) {
				t.Fatalf("said %v", err)
			}
			if left, err := os.ReadFile(path); err != nil || string(left) != text {
				t.Fatalf("the file became %q, %v", left, err)
			}
			if err := a.Reminders(t.Context(), path); err != nil {
				t.Fatal(err)
			}
			if got := todos(t, s); !slices.Equal(got, want) {
				t.Errorf("%q, want %q", got, want)
			}
		})
	}
}

func TestRemindersThatCannotBeReadAreLeft(t *testing.T) {
	a, s := adopter(t, t.TempDir())
	if err := a.Reminders(t.Context(), filepath.Join(t.TempDir(), "none.json")); err != nil {
		t.Errorf("no file: %v", err)
	}
	for _, text := range []string{"{not json", `{"version":9,"reminders":[{"label":"a","at":"2026-06-05T08:30:00Z"}]}`} {
		path := write(t, text)
		if err := a.Reminders(t.Context(), path); err == nil {
			t.Errorf("%s was read", text)
		}
		if left, err := os.ReadFile(path); err != nil || string(left) != text {
			t.Errorf("%s became %s, %v", text, left, err)
		}
	}
	if got := todos(t, s); len(got) != 0 {
		t.Errorf("there are %q", got)
	}
}

func TestFoldersThatAreTakenOverHalfwayAreFinishedNextTime(t *testing.T) {
	home := t.TempDir()
	value := make([]any, 2)
	for i, name := range []string{"work", "own"} {
		if err := os.Mkdir(filepath.Join(home, name), 0o700); err != nil {
			t.Fatal(err)
		}
		value[i] = entry("~/"+name, "")
	}
	a, s := adopter(t, home)
	a.Marks = fullMarks{marks{}, &fails{nth: 1}}
	if err := a.Folders(t.Context(), value); !errors.Is(err, errNoRoom) {
		t.Fatalf("said %v", err)
	}
	if err := a.Folders(t.Context(), value); err != nil || len(folders(t, s)) != 2 {
		t.Errorf("there are %+v, %v", folders(t, s), err)
	}
}
