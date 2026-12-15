package groups

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/calendar"
)

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }
func (systemClock) AfterFunc(d time.Duration, fn func()) func() bool {
	return time.AfterFunc(d, fn).Stop
}

func (systemClock) At(at time.Time, fn func()) func() bool {
	return time.AfterFunc(time.Until(at), fn).Stop
}

type RealCalendar struct{}

func NewRealCalendar() *RealCalendar { return &RealCalendar{} }

func (r *RealCalendar) sources() ([]calendar.Source, error) {
	dir, err := config.Dir(os.Getenv)
	if err != nil {
		return nil, fmt.Errorf("calendar: %w", err)
	}
	cfg := config.Load(dir, config.DiscardDiagnostics).Config()
	home, _ := xdg.OS.Home()
	out := make([]calendar.Source, len(cfg.Clock.Calendars))
	for i, c := range cfg.Clock.Calendars {
		out[i] = calendar.Source{Dir: xdg.ExpandHome(c.Path, home), Color: c.Color.ToCSS()}
	}
	return out, nil
}

func (r *RealCalendar) Between(ctx context.Context, from, until time.Time) ([]calendar.Occurrence, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sources, err := r.sources()
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, nil
	}
	store := calendar.NewStore(systemClock{}, time.Local)
	defer store.Close()
	if err := store.Configure(sources); err != nil {
		return nil, err
	}
	return store.Between(from, until), nil
}
