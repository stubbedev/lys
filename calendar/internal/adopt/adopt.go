// Package adopt takes over the calendars and the reminders that lys-shell kept
// before lys-calendar did, once.
package adopt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/xdg"
)

// remindersVersion is the format of the shell's reminders file.
const remindersVersion = 1

// soon is how long after they are taken over the reminders come whose time
// passed: nothing else tells of them.
const soon = time.Second

// Calendars is what the calendars and reminders go to; a service.Service is
// one.
type Calendars interface {
	Calendars(ctx context.Context) ([]calendarapi.Calendar, error)
	AddCalendar(ctx context.Context, n calendarapi.NewCalendar) (calendarapi.AddedCalendar, error)
	OpenTodos(ctx context.Context, list calendarapi.CalendarID) ([]calendarapi.Task, error)
	AddTodo(ctx context.Context, at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error)
}

// Marks remember which folders were taken over, so that one the user removes
// stays removed; sqlitedb.Marks do.
type Marks interface {
	Marked(ctx context.Context, folder string) (bool, error)
	Mark(ctx context.Context, folder string) error
}

// Adopter takes over what the shell kept.
type Adopter struct {
	To    Calendars
	Marks Marks
	// Home is what ~ stands for.
	Home string
	Now  func() time.Time
	// Untitled is what a reminder of no words is called.
	Untitled string
}

// Folder is a calendar as the shell's configuration had it.
type Folder struct{ Path, Color string }

// parseFolders reads the value of config.FormerCalendarsPath.
func (a Adopter) parseFolders(value any) ([]Folder, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("%s is no list", config.FormerCalendarsPath)
	}
	out := make([]Folder, 0, len(list))
	var errs []error
	for i, entry := range list {
		path, ok := config.PathValue(entry, "path")
		dir, isText := path.(string)
		if !ok || !isText || dir == "" {
			errs = append(errs, fmt.Errorf("%s[%d] has no path", config.FormerCalendarsPath, i))
			continue
		}
		f := Folder{Path: xdg.ExpandHome(dir, a.Home)}
		if color, ok := config.PathValue(entry, "color"); ok {
			f.Color = hexOf(color)
		}
		out = append(out, f)
	}
	return out, errors.Join(errs...)
}

// hexOf is a colour of the shell's configuration as it is without a theme of
// the user's, "" for one that is none.
func hexOf(value any) string {
	text, _ := value.(string)
	color, err := config.ParseColorValue(text)
	if err != nil || color.IsAuto() || color.Kind == config.ColorTransparent {
		return ""
	}
	rgba, ok := styling.ResolveColor(color, styling.Default())
	if !ok {
		return ""
	}
	return styling.HexRGBA(rgba)
}

// Folders adds the calendars that the shell's configuration still names, those
// that were not added before.
func (a Adopter) Folders(ctx context.Context, value any) error {
	folders, err := a.parseFolders(value)
	errs := []error{err}
	there, err := a.To.Calendars(ctx)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, f := range folders {
		errs = append(errs, a.folder(ctx, f, there))
	}
	return errors.Join(errs...)
}

func (a Adopter) folder(ctx context.Context, f Folder, there []calendarapi.Calendar) error {
	done, err := a.Marks.Marked(ctx, f.Path)
	if err != nil || done {
		return err
	}
	if !slices.ContainsFunc(there, func(c calendarapi.Calendar) bool { return c.Kind == calendarapi.Folder && c.Place == f.Path }) {
		if _, err := a.To.AddCalendar(ctx, calendarapi.NewCalendar{Kind: calendarapi.Folder, Place: f.Path, Color: f.Color}); err != nil {
			return fmt.Errorf("take over the calendar %s: %w", f.Path, err)
		}
	}
	return a.Marks.Mark(ctx, f.Path)
}

type remindersFile struct {
	Version   int `json:"version"`
	Reminders []struct {
		Label string    `json:"label"`
		At    time.Time `json:"at"`
	} `json:"reminders"`
}

// Reminders adds the reminders of the file at path as todos and deletes it.
func (a Adopter) Reminders(ctx context.Context, path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // the shell's file in its data directory
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the reminders of the shell: %w", err)
	}
	var file remindersFile
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("read the reminders of the shell %s: %w", path, err)
	}
	if file.Version != remindersVersion {
		return fmt.Errorf("the reminders of the shell %s are of version %d, not %d", path, file.Version, remindersVersion)
	}
	there, err := a.To.OpenTodos(ctx, "")
	if err != nil {
		return err
	}
	for _, r := range file.Reminders {
		todo := calendarapi.Todo{Summary: r.Label, Due: calendarapi.At(r.At.UTC())}
		if todo.Summary == "" {
			todo.Summary = a.Untitled
		}
		if slices.ContainsFunc(there, func(t calendarapi.Task) bool {
			return t.Todo.Summary == todo.Summary && t.Todo.Due.In(time.UTC).Equal(r.At.Truncate(time.Second))
		}) {
			continue
		}
		at := r.At
		if now := a.Now(); !at.After(now) {
			at = now.Add(soon)
		}
		todo.Alarms = []calendarapi.Alarm{{At: calendarapi.At(at.UTC())}}
		if _, err := a.To.AddTodo(ctx, calendarapi.Place{}, todo, calendarapi.RemindAsGiven); err != nil {
			return fmt.Errorf("take over the reminder %q: %w", todo.Summary, err)
		}
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("delete the reminders of the shell, which are todos now: %w", err)
	}
	return nil
}
