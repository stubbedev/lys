package mpris

import (
	"cmp"
	"context"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// announcePace keeps a drag of a player's own volume, or a live stream
// that grows, to ten signals a second.
const announcePace = 100 * time.Millisecond

// Daemon serves the media service on the session bus.
type Daemon struct {
	svc  *Service
	pace time.Duration

	// publishing keeps an older reading of svc from replacing a newer one.
	publishing sync.Mutex
	players    *dbusx.Published[[]PlayerState, []sentPlayer]
	active     *dbusx.Published[string, string]
}

// NewDaemon wraps the service for export.
func NewDaemon(svc *Service) *Daemon { return newDaemon(svc, announcePace) }

func newDaemon(svc *Service, pace time.Duration) *Daemon {
	return &Daemon{svc: svc, pace: pace, players: dbusx.NewPublished(listed, nil), active: dbusx.NewPublished(activePlayer, "")}
}

// Export serves the object and announces its properties on conn until the
// returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	changes, stop := d.svc.Subscribe()
	d.publish()
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name:      Address.Interface,
		Methods:   methods{d: d},
		Published: []dbusx.PublishedProperty{d.players, d.active},
		Pace:      d.pace,
	})
	if err != nil {
		stop()
		return nil, err
	}
	var following sync.WaitGroup
	following.Go(func() {
		for range changes {
			d.publish()
		}
	})
	return func() {
		stop()
		following.Wait()
		unexport()
	}, nil
}

func (d *Daemon) publish() {
	d.publishing.Lock()
	defer d.publishing.Unlock()
	now := d.svc.told()
	dbusx.Publish(d.players.To(now.All), d.active.To(now.Active))
}

func (s *Service) told() Players {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := make([]PlayerState, len(s.players))
	for i, t := range s.players {
		all[i] = t.told()
	}
	return Players{All: all, Active: s.active}
}

func (p Player) told() PlayerState {
	return PlayerState{
		ID: p.BusName, Identity: cmp.Or(p.Identity, p.BusName), DesktopEntry: p.DesktopEntry, State: p.State,
		Title: p.Title, Artist: p.Artist, Album: p.Album, ArtURL: p.ArtURL, Length: p.Length,
		Loop: p.Loop, Shuffle: p.Shuffle, Volume: p.Volume,
		CanSeek: p.CanSeek && !p.RefusesControl, CanGoNext: p.CanGoNext && !p.RefusesControl, CanGoPrevious: p.CanGoPrevious && !p.RefusesControl,
	}
}

// methods are the methods of Media1. One that changes a player answers
// once the properties tell what the player then says of itself.
type methods struct{ d *Daemon }

// on runs do for the player, the active one for "".
func (m methods) on(player string, do func(context.Context, string) error) *dbus.Error {
	name, err := m.d.svc.named(player)
	if err != nil {
		return dbusx.Refuse(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), playerCallTimeout)
	defer cancel()
	return dbusx.Refuse(do(ctx, name))
}

func (m methods) change(player string, do func(context.Context, string) error) *dbus.Error {
	return m.on(player, func(ctx context.Context, name string) error {
		if err := do(ctx, name); err != nil {
			return err
		}
		m.d.svc.reread(name)
		m.d.publish()
		return nil
	})
}

// Play starts or resumes playback.
func (m methods) Play(player string) *dbus.Error { return m.change(player, m.d.svc.Play) }

// Pause pauses playback.
func (m methods) Pause(player string) *dbus.Error { return m.change(player, m.d.svc.Pause) }

// PlayPause toggles playback.
func (m methods) PlayPause(player string) *dbus.Error { return m.change(player, m.d.svc.PlayPause) }

// Stop stops playback.
func (m methods) Stop(player string) *dbus.Error { return m.change(player, m.d.svc.Stop) }

// Next skips forward.
func (m methods) Next(player string) *dbus.Error {
	return m.change(player, m.d.svc.requested(m.d.svc.Next))
}

// Previous skips back.
func (m methods) Previous(player string) *dbus.Error {
	return m.change(player, m.d.svc.requested(m.d.svc.Previous))
}

// Position is how many ms into its track the player is.
func (m methods) Position(player string) (position int64, derr *dbus.Error) {
	derr = m.on(player, func(ctx context.Context, name string) error {
		at, err := m.d.svc.Position(ctx, name)
		position = at.Milliseconds()
		return err
	})
	return position, derr
}

// SetPosition moves to position, in ms, within the track; one before its
// start is the start, and one past its end is refused.
func (m methods) SetPosition(player string, position int64) *dbus.Error {
	return m.on(player, func(ctx context.Context, name string) error {
		return m.d.svc.SetPosition(ctx, name, intconv.Duration(max(position, 0), time.Millisecond))
	})
}

// SetShuffle turns shuffle on or off.
func (m methods) SetShuffle(player string, on bool) *dbus.Error {
	return m.change(player, func(ctx context.Context, name string) error { return m.d.svc.SetShuffle(ctx, name, on) })
}

// ToggleShuffle turns shuffle on when it is off, and off when it is on.
func (m methods) ToggleShuffle(player string) *dbus.Error {
	return m.change(player, m.d.svc.ToggleShuffle)
}

// SetLoop takes none, track or playlist.
func (m methods) SetLoop(player, mode string) *dbus.Error {
	var loop LoopMode
	if err := loop.UnmarshalText([]byte(mode)); err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	return m.change(player, func(ctx context.Context, name string) error { return m.d.svc.SetLoop(ctx, name, loop) })
}

// SetActivePlayer picks the active player; "" is the one that is.
func (m methods) SetActivePlayer(player string) *dbus.Error {
	return m.on(player, func(_ context.Context, name string) error {
		if err := m.d.svc.SetActive(name); err != nil {
			return err
		}
		m.d.publish()
		return nil
	})
}
