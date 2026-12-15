package groups

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/spawn"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcher/typetext"
)

const (
	launcherSettle  = 150 * time.Millisecond
	launcherMaxWait = 3 * time.Second
)

type RealLauncher struct {
	conn        *dbus.Conn
	spawner     *spawn.Spawner
	settings    *search.SettingsPages
	resolveOnce sync.Once
	resolver    opener.Resolver
}

func NewRealLauncher(conn *dbus.Conn) *RealLauncher {
	return &RealLauncher{
		conn:     conn,
		spawner:  spawn.New(),
		settings: search.NewSettingsPages(settingspage.NewLister()),
	}
}

func (r *RealLauncher) config() (*config.Config, error) {
	dir, err := config.Dir(os.Getenv)
	if err != nil {
		return nil, err
	}
	return config.Load(dir, config.DiscardDiagnostics).Config(), nil
}

func (r *RealLauncher) opener() opener.Resolver {
	r.resolveOnce.Do(func() {
		r.resolver = opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	})
	return r.resolver
}

func (r *RealLauncher) root(cfg *config.Config) *search.Level {
	home, _ := xdg.OS.Home()
	env := search.RealEnv(
		r.spawner,
		r.opener,
		launcher.FindTerminal(cfg.Launcher.Terminal, os.Getenv),
		nil,
	)
	d := search.Deps{
		Getenv:          os.Getenv,
		Now:             time.Now,
		Env:             env,
		ApplicationDirs: desktopentry.ApplicationDirs(xdg.OS),
		SettingsPages:   r.settings,
		Emoji:           modes.EmojiTable(os.Getenv),
		After:           search.Wait,
		SkinTone:        search.SkinToneOf(cfg.Launcher.Emoji.SkinTone),
	}
	return search.NewRoot(cfg.Launcher.Search, cfg.Power, d, home)
}

type launcherSink struct {
	root *search.Level

	mu      sync.Mutex
	rows    []LauncherRow
	query   string
	seq     uint64
	seen    bool
	changed chan struct{}
}

func newLauncherSink(root *search.Level) *launcherSink {
	return &launcherSink{root: root, changed: make(chan struct{}, 1)}
}

func (s *launcherSink) Results(f search.Frame) {
	rows := make([]LauncherRow, 0, len(f.Rows))
	section := ""
	for _, row := range f.Rows {
		if row.Header != "" {
			section = row.Header
			continue
		}
		if row.Entry == nil {
			continue
		}
		id, _ := row.RowID(s.root)
		rows = append(rows, LauncherRow{
			ID: string(id), Title: row.Entry.Title, Subtitle: row.Entry.Subtitle, Section: section,
		})
	}
	s.mu.Lock()
	s.rows = rows
	s.query = f.Query
	s.seq = f.QuerySeq
	s.seen = true
	s.mu.Unlock()
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

func (s *launcherSink) Finish(search.Ending) {}

func (s *launcherSink) Notice(string) {}

func (s *launcherSink) snapshot() ([]LauncherRow, string, uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rows, s.query, s.seq, s.seen
}

func stopSearchEngine(e *search.Engine) {
	e.Stop()
	select {
	case <-e.Done():
	case <-time.After(time.Second):
	}
}

func (r *RealLauncher) Search(ctx context.Context, query string, limit int) ([]LauncherRow, error) {
	cfg, err := r.config()
	if err != nil {
		return nil, err
	}
	root := r.root(cfg)
	sink := newLauncherSink(root)
	eng := search.Start(search.EngineDeps{
		Spawn:   func(fn func()) { go fn() },
		Root:    root,
		Sink:    sink,
		Deliver: func(fn func()) { fn() },
	})
	defer stopSearchEngine(eng)
	eng.SetQuery(query, 1)
	deadline := time.NewTimer(launcherMaxWait)
	defer deadline.Stop()
	settle := time.NewTimer(launcherSettle)
	defer settle.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			rows, q, seq, seen := sink.snapshot()
			if seen && q == query && seq >= 1 {
				return trimRows(rows, limit), nil
			}
			return nil, fmt.Errorf("launcher: search timed out")
		case <-sink.changed:
			if !settle.Stop() {
				select {
				case <-settle.C:
				default:
				}
			}
			settle.Reset(launcherSettle)
		case <-settle.C:
			rows, q, seq, seen := sink.snapshot()
			if !seen || q != query || seq < 1 {
				settle.Reset(launcherSettle)
				continue
			}
			return trimRows(rows, limit), nil
		}
	}
}

func trimRows(rows []LauncherRow, limit int) []LauncherRow {
	if limit > 0 && len(rows) > limit {
		return rows[:limit]
	}
	return rows
}

func (r *RealLauncher) Run(ctx context.Context, raw string) (LauncherRunResult, error) {
	var id rowid.ID
	var err error
	if strings.HasPrefix(raw, rowid.Scheme+":") {
		id, err = rowid.ParseURL(raw)
	} else {
		id, err = rowid.Parse(raw)
	}
	if err != nil {
		return LauncherRunResult{}, err
	}
	cfg, err := r.config()
	if err != nil {
		return LauncherRunResult{}, err
	}
	outcome, err := search.RunRow(ctx, r.root(cfg), id)
	if err != nil {
		return LauncherRunResult{}, err
	}
	switch o := outcome.(type) {
	case nil:
		return LauncherRunResult{Action: "canceled"}, nil
	case search.Close:
		return LauncherRunResult{Action: "closed"}, nil
	case search.Cancel:
		return LauncherRunResult{Action: "canceled"}, nil
	case search.CloseThen:
		if o.Run != nil {
			o.Run()
		}
		return LauncherRunResult{Action: "closed"}, nil
	case search.Copy:
		if r.conn == nil {
			return LauncherRunResult{}, errors.New("launcher: no session bus to copy with")
		}
		if err := r.conn.Object(clipboardipc.ServiceName, clipboardipc.ServicePath).
			CallWithContext(ctx, clipboardipc.ServiceName+".CopyText", 0, o.Text).Err; err != nil {
			return LauncherRunResult{}, err
		}
		return LauncherRunResult{Action: "copied"}, nil
	case search.Type:
		if err := typetext.Type(o.Text, o.CaretBack); err != nil {
			return LauncherRunResult{}, err
		}
		return LauncherRunResult{Action: "typed"}, nil
	case search.Paste:
		if err := typetext.Paste(); err != nil {
			return LauncherRunResult{}, err
		}
		return LauncherRunResult{Action: "pasted"}, nil
	case search.Stay:
		return LauncherRunResult{Action: "done", Message: o.Message}, nil
	case search.Failed:
		if o.Err != nil {
			return LauncherRunResult{}, fmt.Errorf("%s: %w", o.Summary, o.Err)
		}
		return LauncherRunResult{}, errors.New(o.Summary)
	}
	return LauncherRunResult{}, fmt.Errorf("launcher: row %s needs the interactive launcher", raw)
}

func (r *RealLauncher) History(ctx context.Context, mode string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h, err := launcher.OpenHistory(time.Now)
	if err != nil {
		return nil, err
	}
	defer func() { _ = h.Close() }()
	return h.Recent(mode)
}

func (r *RealLauncher) ClearHistory(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	h, err := launcher.OpenHistory(time.Now)
	if err != nil {
		return err
	}
	defer func() { _ = h.Close() }()
	return h.Clear()
}
