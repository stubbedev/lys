package launcher

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

// searchPatience is how long a search for another program waits for the
// sources.
const searchPatience = 3 * time.Second

// served is the surface's launcher for other programs. It draws on what
// the panel draws on, and shows nothing.
type served struct{ s *Surface }

// Served is the launcher to export.
func (s *Surface) Served() launcherbus.Launcher { return served{s} }

// onLoop runs fn on the UI loop, for any other goroutine, and returns once
// it has.
func (s *Surface) onLoop(ctx context.Context, fn func()) error {
	done := make(chan struct{})
	s.d.Invoke(func() {
		fn()
		close(done)
	})
	return awaited(ctx, done)
}

func awaited(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for the shell: %w", ctx.Err())
	}
}

// Search implements launcherbus.Launcher.
func (l served) Search(ctx context.Context, query string, limit uint32) ([]launcherbus.Row, error) {
	var (
		root         *search.Level
		openFrecency func() (*search.Frecency, error)
	)
	if err := l.s.onLoop(ctx, func() {
		cfg := l.s.d.Config()
		root, openFrecency = l.s.searchRoot(cfg), l.s.learns(cfg)
	}); err != nil {
		return nil, err
	}
	var learned *search.Frecency
	if openFrecency != nil {
		var err error
		if learned, err = openFrecency(); err != nil {
			log.Printf("launcher: %v", err)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, searchPatience)
	defer cancel()
	return servedRows(root, search.Once(ctx, root, learned, query), limit), nil
}

// servedRows are the first limit rows of a search at root, each with the
// heading it is under, or its own section's in a list without headings.
func servedRows(root *search.Level, rows []search.Row, limit uint32) []launcherbus.Row {
	out := make([]launcherbus.Row, 0, min(len(rows), int(limit)))
	heading := ""
	for _, row := range rows {
		if len(out) == int(limit) {
			break
		}
		if row.Entry == nil {
			heading = row.Header
			continue
		}
		section := heading
		if section == "" {
			section = row.Section()
		}
		id, _ := row.RowID(root)
		out = append(out, launcherbus.Row{ID: string(id), Title: row.Entry.Title, Subtitle: row.Entry.Subtitle, Section: section})
	}
	return out
}

// Run implements launcherbus.Launcher.
func (l served) Run(ctx context.Context, row string) (launcherbus.Result, error) {
	id, err := rowid.ParseTarget(row)
	if err != nil {
		return launcherbus.Result{}, dbusx.ErrInvalidArgs.Errorf("%v", err)
	}
	var root *search.Level
	if err := l.s.onLoop(ctx, func() { root = l.s.searchRoot(l.s.d.Config()) }); err != nil {
		return launcherbus.Result{}, err
	}
	outcome, err := search.RunRow(ctx, root, id)
	if err != nil {
		if r, ok := noRowReason(err); ok {
			err = r.refusal.Errorf("%v", err)
		}
		return launcherbus.Result{}, err
	}
	return l.ran(ctx, id, outcome)
}

// ran does what the row's action asked of the launcher, as far as it needs
// no window.
func (l served) ran(ctx context.Context, id rowid.ID, outcome search.Outcome) (launcherbus.Result, error) {
	switch o := outcome.(type) {
	case nil:
		if err := ctx.Err(); err != nil {
			return launcherbus.Result{}, fmt.Errorf("run row %s: %w", id, err)
		}
		return launcherbus.Result{}, dbusx.ErrCancelled.Errorf("row %s was cancelled", id)
	case search.Ending:
		e := servedEnding{ctx: ctx, s: l.s, id: id}
		o.End(&e)
		return launcherbus.Result{Did: e.did}, e.err
	case search.Stay:
		return launcherbus.Result{Did: launcherbus.Done, Message: o.Message}, nil
	case search.Reload:
		return launcherbus.Result{Did: launcherbus.Done}, nil
	case search.Failed:
		return launcherbus.Result{}, fmt.Errorf("%s: %w", o.Summary, o.Err)
	case search.Push:
		abandon(o.Level)
	case search.Replace:
		abandon(o.Level)
	}
	return launcherbus.Result{}, dbusx.ErrUnavailable.Errorf("row %s needs the launcher's window", id)
}

// abandon ends what a level that is not entered holds.
func abandon(l *search.Level) {
	if l.Leave != nil {
		l.Leave()
	}
}

// servedEnding does what an ending asks before it says that it is done. No
// panel is there to leave the screen first.
type servedEnding struct {
	ctx context.Context
	s   *Surface
	id  rowid.ID
	did launcherbus.Did
	err error
}

// Close implements search.Ender.
func (e *servedEnding) Close() { e.did = launcherbus.Closed }

// Cancel implements search.Ender.
func (e *servedEnding) Cancel() { e.err = dbusx.ErrCancelled.Errorf("row %s was cancelled", e.id) }

// CloseThen implements search.Ender.
func (e *servedEnding) CloseThen(run func()) { e.ended(launcherbus.Closed, e.s.onLoop(e.ctx, run)) }

// Copy implements search.Ender.
func (e *servedEnding) Copy(text string) {
	var copied error
	err := e.s.onLoop(e.ctx, func() { copied = e.s.d.Copy(text) })
	if err == nil {
		err = copied
	}
	e.ended(launcherbus.Copied, err)
}

// Type implements search.Ender.
func (e *servedEnding) Type(t search.Type) {
	e.ended(launcherbus.Typed, e.s.d.Type(t.Text, t.CaretBack))
}

// Paste implements search.Ender. The row has only asked the loop to put
// what it pastes on the clipboard, and the compositor takes that over
// another connection than the keys that paste.
func (e *servedEnding) Paste() {
	settled := make(chan struct{})
	e.s.d.Invoke(func() { e.s.d.After(typeSettle, func() { close(settled) }) })
	err := awaited(e.ctx, settled)
	if err == nil {
		err = e.s.d.Paste()
	}
	e.ended(launcherbus.Pasted, err)
}

func (e *servedEnding) ended(did launcherbus.Did, err error) {
	if err != nil {
		e.err = fmt.Errorf("run row %s: %w", e.id, err)
		return
	}
	e.did = did
}

// History implements launcherbus.Launcher.
func (l served) History(_ context.Context, mode string) (entries []string, err error) {
	h, err := l.s.d.OpenHistory()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, h.Close()) }()
	return h.Recent(mode)
}

// ClearHistory implements launcherbus.Launcher.
func (l served) ClearHistory(context.Context) (err error) {
	h, err := l.s.d.OpenHistory()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, h.Close()) }()
	if err := h.Clear(); err != nil {
		return err
	}
	learned, err := l.s.openFrecency()
	if learned == nil {
		return err
	}
	return learned.Clear()
}
