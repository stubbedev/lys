// Package mpris is the media player service over MPRIS2 (D-Bus): it
// discovers players by bus name, keeps each one's snapshot current from
// PropertiesChanged, picks the active player (SelectBest), and drives the
// transport (play/pause, stop, next, previous, seek, loop, shuffle).
package mpris

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/glob"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/mpris2"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// ErrNoPlayer reports a control aimed at a bus name the service does
// not track.
var ErrNoPlayer = dbusx.ErrNotFound.Errorf("no such player")

// ErrNotControllable reports a method call or a property write on a
// player whose CanControl is false.
var ErrNotControllable = dbusx.ErrUnavailable.Errorf("the player cannot be controlled")

var errNoActivePlayer = dbusx.ErrNotFound.Errorf("there is no active player")

func noPlayer(busName string) error { return fmt.Errorf("%w: %s", ErrNoPlayer, busName) }

const playerCallTimeout = 5 * time.Second

// Player is one player's snapshot.
type Player struct {
	// BusName is the full well-known name (org.mpris.MediaPlayer2.x).
	BusName      string
	Identity     string
	DesktopEntry string

	Title   string
	Artist  string
	Album   string
	ArtURL  string
	TrackID string
	// Length is the track length; zero when the player reports none.
	Length time.Duration

	State PlaybackState
	// Loop and Shuffle are the unsupported mode for a player that does not
	// publish the property.
	Loop    LoopMode
	Shuffle ShuffleMode

	// RefusesControl is true only for a player that reports CanControl
	// false; the transport refuses such a player without calling it.
	RefusesControl bool
	// RefusesPlay and RefusesPause are true only for a player that reports
	// CanPlay or CanPause false.
	RefusesPlay   bool
	RefusesPause  bool
	CanGoNext     bool
	CanGoPrevious bool
	CanSeek       bool
	// Volume is in percent, 0 when the player publishes none.
	Volume float64
}

// SelectBest picks the player of the first priority pattern (in order)
// that matches a player's bus name, else the first playing player, else
// the first player, and the zero Player of none. Patterns are case-sensitive glob.Wildcard patterns.
func SelectBest(players []Player, priority []string) Player {
	for _, pattern := range priority {
		for _, p := range players {
			if glob.Wildcard(pattern, p.BusName) {
				return p
			}
		}
	}
	for _, p := range players {
		if p.State == StatePlaying {
			return p
		}
	}
	if len(players) > 0 {
		return players[0]
	}
	return Player{}
}

// Ignored reports whether any pattern matches the bus name, as the
// case-sensitive glob.Wildcard patterns players-ignored documents.
func Ignored(busName string, patterns []string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool { return glob.Wildcard(pattern, busName) })
}

// Source is what the media module and dropdown read and drive.
type Source interface {
	// Players lists the tracked players in discovery order.
	Players() []Player
	// Active returns the active player; false when there is none.
	Active() (Player, bool)
	// SetActive makes the tracked player with that bus name active (the
	// source picker); unknown names are ErrNoPlayer.
	SetActive(busName string) error
	// Subscribe returns a feed that ticks on every player-set, active,
	// or snapshot change; stop ends it.
	Subscribe() (<-chan struct{}, func())
	// PlayPause, Stop, Next, and Previous drive the transport.
	PlayPause(ctx context.Context, busName string) error
	Stop(ctx context.Context, busName string) error
	Next(ctx context.Context, busName string) error
	Previous(ctx context.Context, busName string) error
	// SetPosition seeks the current track to pos.
	SetPosition(ctx context.Context, busName string, pos time.Duration) error
	// ToggleLoop and ToggleShuffle step the loop cycle and flip shuffle.
	ToggleLoop(ctx context.Context, busName string) error
	ToggleShuffle(ctx context.Context, busName string) error
	// Position reads the live playback position (MPRIS emits no change
	// signal for it, so the dropdown polls).
	Position(ctx context.Context, busName string) (time.Duration, error)
}

// Service is the live Source on a bus.
type Service struct {
	conn     *dbus.Conn
	ignored  []string
	priority []string

	membership sync.Mutex
	names      *dbusx.Watch

	mu      sync.Mutex
	players []*tracked
	active  string
	ticks   *feed.Tick

	ctx    context.Context
	cancel context.CancelFunc

	now    func() time.Time
	tracks *feed.Feed[TrackChange]
}

// tracked is a player the service follows. Service.mu guards its Player
// and requestedUntil.
type tracked struct {
	Player

	watch *dbusx.Watch
	// requestedUntil is until when the player's next track change is one
	// the user asked for, zero while none is awaited.
	requestedUntil time.Time

	// updating keeps an older reading from replacing a newer one.
	updating sync.Mutex
	// asOf is, for each facet's interface, the reply it was last read from.
	// updating guards it.
	asOf map[string]dbus.Sequence
}

// TrackChange is the active player moving to another track. Requested
// marks a change the user asked for through the daemon's Next or
// Previous (a media key, `lysctl media next`), not the player
// advancing on its own.
type TrackChange struct {
	Player    Player
	Requested bool
}

const requestWindow = 3 * time.Second

func (p Player) sameTrack(q Player) bool {
	return p.TrackID == q.TrackID && p.Title == q.Title && p.Artist == q.Artist && p.Album == q.Album
}

// New starts the service on conn, which stays the caller's: it watches
// the bus announce player names changing owner, discovers the players
// already on the bus, and follows each one's PropertiesChanged until
// Close. ignored and priority are the players-ignored and
// player-priority config lists.
func New(conn *dbus.Conn, ignored, priority []string) (*Service, error) {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{
		conn:     conn,
		ignored:  ignored,
		priority: priority,
		ticks:    feed.NewTick(),
		ctx:      ctx,
		cancel:   cancel,
		now:      time.Now,
		tracks:   feed.New[TrackChange](4),
	}
	s.membership.Lock()
	names, err := dbusx.WatchSignals(ctx, conn, dbusx.FromBus(), logFailure,
		dbusx.OnNameOwnerChanged(s.ownerChanged).WithArg0Namespace(mpris2.RootInterface))
	if err != nil {
		s.membership.Unlock()
		cancel()
		return nil, fmt.Errorf("mpris: watch player names: %w", err)
	}
	s.names = names
	err = s.discover()
	s.membership.Unlock()
	if err != nil {
		cancel()
		return nil, errors.Join(err, names.Stop())
	}
	return s, nil
}

func (s *Service) discover() error {
	listing, cancel := context.WithTimeout(s.ctx, playerCallTimeout)
	defer cancel()
	listed, err := dbusx.Names(listing, s.conn)
	if err != nil {
		return fmt.Errorf("mpris: %w", err)
	}
	for _, name := range listed {
		if strings.HasPrefix(name, mpris2.BusNamePrefix) && !Ignored(name, s.ignored) {
			if err := s.add(name); err != nil {
				log.Printf("mpris: %v", err)
			}
		}
	}
	return nil
}

func logFailure(err error) { log.Printf("mpris: %v", err) }

// Close stops following the bus and returns once every watch of the
// service has ended; the connection stays open.
func (s *Service) Close() error {
	s.cancel()
	errs := []error{s.names.Stop()}
	s.mu.Lock()
	players := slices.Clone(s.players)
	s.mu.Unlock()
	for _, t := range players {
		errs = append(errs, t.watch.Stop())
	}
	s.ticks.Close()
	s.tracks.Close()
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("mpris: close: %w", err)
	}
	return nil
}

// ownerChanged adds, removes, or replaces a player as its bus name
// changes owner.
func (s *Service) ownerChanged(change dbusx.OwnerChange, _ dbus.Sequence) error {
	if !strings.HasPrefix(change.Name, mpris2.BusNamePrefix) {
		return nil
	}
	s.membership.Lock()
	defer s.membership.Unlock()
	if change.NewOwner == "" || Ignored(change.Name, s.ignored) {
		return s.remove(change.Name)
	}
	return s.add(change.Name)
}

// playerRoutes take over what t announces, once ready is closed.
func (s *Service) playerRoutes(t *tracked, ready <-chan struct{}) []dbusx.Route {
	follow := func(of facet) dbusx.Route {
		return dbusx.On(dbusx.PropertiesChanged, mpris2.Path, func(change dbusx.ChangedProperties, sent dbus.Sequence) error {
			<-ready
			return s.changed(t, of, change, sent)
		}).WithArg0(of.iface)
	}
	return []dbusx.Route{follow(playback), follow(root)}
}

// add reads a player, replacing one tracked under its name, and
// re-selects the active one, as handle_player_added does on every
// arrival. Its PropertiesChanged are watched before it is read and
// handled only once the read is stored, so that none is lost. The caller
// holds membership.
func (s *Service) add(name string) error {
	if err := s.remove(name); err != nil {
		return err
	}
	t := &tracked{BusName: name, asOf: map[string]dbus.Sequence{}}
	ready := make(chan struct{})
	w, err := dbusx.WatchSignals(s.ctx, s.conn, dbusx.FromOwner(name), logFailure, s.playerRoutes(t, ready)...)
	if err != nil {
		return fmt.Errorf("follow new player %s: %w", name, err)
	}
	t.watch = w
	err = s.read(t, &t.Player, root)
	if err == nil {
		err = s.read(t, &t.Player, playback)
	}
	if err == nil {
		s.track(t)
	}
	close(ready)
	if err != nil {
		return errors.Join(fmt.Errorf("read new player: %w", err), w.Stop())
	}
	s.notify()
	return nil
}

func (s *Service) track(t *tracked) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.players = append(s.players, t)
	s.selectBestLocked()
}

func (s *Service) selectBestLocked() {
	s.active = SelectBest(s.playersLocked(), s.priority).BusName
}

// remove drops a player and stops following it; the active one leaving
// re-selects (handle_player_removed). The caller holds membership.
func (s *Service) remove(name string) error {
	s.mu.Lock()
	t := s.trackedLocked(name)
	if t == nil {
		s.mu.Unlock()
		return nil
	}
	s.players = slices.DeleteFunc(s.players, func(other *tracked) bool { return other == t })
	if s.active == name {
		s.selectBestLocked()
	}
	s.mu.Unlock()
	s.notify()
	if err := t.watch.Stop(); err != nil {
		return fmt.Errorf("stop following %s: %w", name, err)
	}
	return nil
}

// trackedLocked is the player with that bus name, nil when there is none.
func (s *Service) trackedLocked(busName string) *tracked {
	for _, t := range s.players {
		if t.BusName == busName {
			return t
		}
	}
	return nil
}

// store replaces the player's snapshot, reporting whether that changed
// it, and the track change it is when the active player moved to
// another titled track.
func (s *Service) store(t *tracked, p Player) (bool, TrackChange, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(s.players, t) {
		return false, TrackChange{}, false
	}
	prev := t.Player
	t.Player = p
	if prev.sameTrack(p) || p.Title == "" || p.BusName != s.active {
		return prev != p, TrackChange{}, false
	}
	asked := !s.now().After(t.requestedUntil)
	t.requestedUntil = time.Time{}
	return true, TrackChange{Player: p, Requested: asked}, true
}

// requested wraps a transport call as one the user asked for: the
// player's next track change within requestWindow is Requested.
func (s *Service) requested(run func(context.Context, string) error) func(context.Context, string) error {
	return func(ctx context.Context, busName string) error {
		s.awaitTrack(busName, s.now().Add(requestWindow))
		err := run(ctx, busName)
		if err != nil {
			s.awaitTrack(busName, time.Time{})
		}
		return err
	}
}

func (s *Service) awaitTrack(busName string, until time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.trackedLocked(busName); t != nil {
		t.requestedUntil = until
	}
}

// TrackChanges returns a feed of the active player's track changes;
// stop ends it.
func (s *Service) TrackChanges() (<-chan TrackChange, func()) { return s.tracks.Subscribe() }

// changed takes over what the player announced of one facet. A change
// sent before the player answered the last read of the facet is in what
// was read, or came while the player was answering; where the two differ
// only the player can say which is newer, as it can for a property that
// changed without its value being told.
func (s *Service) changed(t *tracked, of facet, change dbusx.ChangedProperties, sent dbus.Sequence) error {
	t.updating.Lock()
	defer t.updating.Unlock()
	before, ok := s.snapshot(t)
	if !ok {
		return nil
	}
	p := before
	odd := of.update(&p, change.Changed)
	if slices.ContainsFunc(change.Invalidated, of.tells) || sent <= t.asOf[of.iface] && p != before {
		if err := s.read(t, &p, of); err != nil {
			return errors.Join(odd, fmt.Errorf("re-read what changed: %w", err))
		}
	}
	s.update(t, p)
	return odd
}

// refresh re-reads one facet of a player that is still tracked.
func (s *Service) refresh(t *tracked, of facet) error {
	t.updating.Lock()
	defer t.updating.Unlock()
	p, ok := s.snapshot(t)
	if !ok {
		return nil
	}
	if err := s.read(t, &p, of); err != nil {
		return fmt.Errorf("refresh: %w", err)
	}
	s.update(t, p)
	return nil
}

func (s *Service) update(t *tracked, p Player) {
	changed, change, moved := s.store(t, p)
	if moved {
		s.tracks.Publish(change)
	}
	if changed {
		s.notify()
	}
}

func (s *Service) snapshot(t *tracked) (Player, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return t.Player, slices.Contains(s.players, t)
}

// reread refreshes what a control may have changed, for a caller that
// tells it before the player announces it. The control is done, so a
// player that cannot be read is only logged; one that left was not.
func (s *Service) reread(busName string) {
	s.mu.Lock()
	t := s.trackedLocked(busName)
	s.mu.Unlock()
	if t == nil {
		return
	}
	if err := s.refresh(t, playback); err != nil && !dbusx.Gone(err) {
		logFailure(err)
	}
}

// property is one property of a player and what it sets of the snapshot.
type property struct {
	name string
	set  func(*Player, dbus.Variant) error
}

// kept hands a property's value to keep as a T, and the zero T where it is
// of another type.
func kept[T any](keep func(*Player, T)) func(*Player, dbus.Variant) error {
	return func(p *Player, v dbus.Variant) error {
		value, err := dbusx.VariantAs[T](v)
		keep(p, value)
		return err
	}
}

// facet is what one interface of a player tells of it.
type facet struct {
	iface      string
	properties []property
	// forget sets what the interface tells back to what a player without
	// any of its properties has.
	forget func(*Player)
}

var root = facet{
	iface: mpris2.RootInterface,
	properties: []property{
		{"Identity", kept(func(p *Player, name string) { p.Identity = name })},
		{"DesktopEntry", kept(func(p *Player, id string) { p.DesktopEntry = id })},
	},
	forget: func(p *Player) { p.Identity, p.DesktopEntry = "", "" },
}

var playback = facet{
	iface: mpris2.PlayerInterface,
	properties: []property{
		{"PlaybackStatus", kept(func(p *Player, status string) { p.State = StateFromString(status) })},
		{"LoopStatus", kept(func(p *Player, status string) { p.Loop = ParseLoopMode(status) })},
		{"Shuffle", kept(func(p *Player, on bool) { p.Shuffle = shuffleMode(on) })},
		{"Volume", kept(func(p *Player, share float64) { p.Volume = volumePercent(share) })},
		{"Metadata", (*Player).setTrack},
		{"CanControl", kept(func(p *Player, can bool) { p.RefusesControl = !can })},
		{"CanPlay", kept(func(p *Player, can bool) { p.RefusesPlay = !can })},
		{"CanPause", kept(func(p *Player, can bool) { p.RefusesPause = !can })},
		{"CanGoNext", kept(func(p *Player, can bool) { p.CanGoNext = can })},
		{"CanGoPrevious", kept(func(p *Player, can bool) { p.CanGoPrevious = can })},
		{"CanSeek", kept(func(p *Player, can bool) { p.CanSeek = can })},
	},
	forget: func(p *Player) {
		*p = Player{BusName: p.BusName, Identity: p.Identity, DesktopEntry: p.DesktopEntry}
	},
}

func (f facet) tells(name string) bool {
	return slices.ContainsFunc(f.properties, func(known property) bool { return known.name == name })
}

// update sets of p what props has. The error is of the values that are
// not what they are to be, each left out alone.
func (f facet) update(p *Player, props map[string]dbus.Variant) error {
	var errs []error
	for _, known := range f.properties {
		if v, ok := props[known.name]; ok {
			if err := known.set(p, v); err != nil {
				errs = append(errs, fmt.Errorf("%s of %s: %w", known.name, p.BusName, err))
			}
		}
	}
	return errors.Join(errs...)
}

// replace is update for props being all there is of the facet.
func (f facet) replace(p *Player, props map[string]dbus.Variant) error {
	f.forget(p)
	return f.update(p, props)
}

func (p *Player) setTrack(v dbus.Variant) error {
	meta, err := dbusx.VariantAs[map[string]dbus.Variant](v)
	if err != nil {
		p.Title, p.Artist, p.Album, p.ArtURL, p.TrackID, p.Length = "", "", "", "", "", 0
		return err
	}
	title, errTitle := entryOf(meta, "xesam:title", variantString)
	artists, errArtists := entryOf(meta, "xesam:artist", variantStringArray)
	album, errAlbum := entryOf(meta, "xesam:album", variantString)
	art, errArt := entryOf(meta, "mpris:artUrl", variantString)
	id, errID := entryOf(meta, "mpris:trackid", variantString)
	length, errLength := entryOf(meta, "mpris:length", variantMicros)
	p.Title, p.Artist, p.Album, p.ArtURL, p.TrackID, p.Length = title, strings.Join(artists, ", "), album, art, id, length
	return errors.Join(errTitle, errArtists, errAlbum, errArt, errID, errLength)
}

// entryOf is what read makes of the value meta has under key, the zero T
// where it has none.
func entryOf[T any](meta map[string]dbus.Variant, key string, read func(dbus.Variant) (T, error)) (T, error) {
	var value T
	v, ok := meta[key]
	if !ok {
		return value, nil
	}
	value, err := read(v)
	if err != nil {
		return value, fmt.Errorf("%s: %w", key, err)
	}
	return value, nil
}

// read replaces one facet of p with what the player t tells now. The
// caller holds t.updating once t is tracked.
func (s *Service) read(t *tracked, p *Player, of facet) error {
	ctx, cancel := context.WithTimeout(s.ctx, playerCallTimeout)
	defer cancel()
	props, answered, err := dbusx.GetAllAsOf(ctx, s.conn.Object(p.BusName, mpris2.Path), of.iface)
	if err != nil {
		return err
	}
	if odd := of.replace(p, props); odd != nil {
		logFailure(odd)
	}
	t.asOf[of.iface] = answered
	return dbus.CloseFDs([]any{props})
}

// notify ticks every subscriber, coalescing per feed.
func (s *Service) notify() { feed.Notify(s.ticks) }

// Subscribe implements Source.
func (s *Service) Subscribe() (<-chan struct{}, func()) { return s.ticks.Subscribe() }

// Players implements Source.
func (s *Service) Players() []Player {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.playersLocked()
}

func (s *Service) playersLocked() []Player {
	out := make([]Player, len(s.players))
	for i, t := range s.players {
		out[i] = t.Player
	}
	return out
}

// Active implements Source.
func (s *Service) Active() (Player, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.trackedLocked(s.active); t != nil {
		return t.Player, true
	}
	return Player{}, false
}

// SetActive implements Source.
func (s *Service) SetActive(busName string) error {
	s.mu.Lock()
	found := s.trackedLocked(busName) != nil
	if found {
		s.active = busName
	}
	s.mu.Unlock()
	if !found {
		return noPlayer(busName)
	}
	s.notify()
	return nil
}

// named is the bus name of the player called player, the active one for "".
func (s *Service) named(player string) (string, error) {
	if player != "" {
		return player, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == "" {
		return "", errNoActivePlayer
	}
	return s.active, nil
}

// lookup returns the tracked snapshot for a control.
func (s *Service) lookup(busName string) (Player, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.trackedLocked(busName); t != nil {
		return t.Player, nil
	}
	return Player{}, noPlayer(busName)
}

// controlled is a tracked player that accepts control, the only
// player a method call or a property write reaches.
type controlled Player

// control returns the tracked snapshot of a player that accepts
// control, ErrNotControllable for one that reports CanControl false.
func (s *Service) control(busName string) (controlled, error) {
	p, err := s.lookup(busName)
	if err != nil {
		return controlled{}, err
	}
	if p.RefusesControl {
		return controlled{}, fmt.Errorf("%w: %s", ErrNotControllable, busName)
	}
	return controlled(p), nil
}

// cannot refuses what the player tells it cannot do, without asking it.
func (p controlled) cannot(what string) error {
	return dbusx.ErrUnavailable.Errorf("%s cannot %s", p.BusName, what)
}

// call runs one Player-interface method on a player that accepts
// control.
func (s *Service) call(ctx context.Context, p controlled, method string, args ...any) error {
	if err := s.conn.Object(p.BusName, mpris2.Path).CallWithContext(ctx, mpris2.PlayerInterface+"."+method, 0, args...).Err; err != nil {
		return fmt.Errorf("%s of %s: %w", method, p.BusName, err)
	}
	return nil
}

// setProp writes one Player-interface property on a player that
// accepts control.
func (s *Service) setProp(ctx context.Context, p controlled, prop string, value any) error {
	if err := s.conn.Object(p.BusName, mpris2.Path).CallWithContext(ctx, dbusx.MethodSet, 0, mpris2.PlayerInterface, prop, dbus.MakeVariant(value)).Err; err != nil {
		return fmt.Errorf("set %s of %s: %w", prop, p.BusName, err)
	}
	return nil
}

// CanPlayPause reports whether PlayPause does anything: whether a player
// that plays can be paused, and any other can be played.
func (p Player) CanPlayPause() bool {
	if p.RefusesControl {
		return false
	}
	if p.State == StatePlaying {
		return !p.RefusesPause
	}
	return !p.RefusesPlay
}

// transport runs the argument-less Player-interface method that does what,
// on a tracked player that accepts control and can.
func (s *Service) transport(ctx context.Context, busName, method, what string, can func(Player) bool) error {
	p, err := s.control(busName)
	if err != nil {
		return err
	}
	if !can(Player(p)) {
		return p.cannot(what)
	}
	return s.call(ctx, p, method)
}

// PlayPause implements Source.
func (s *Service) PlayPause(ctx context.Context, busName string) error {
	return s.transport(ctx, busName, "PlayPause", "switch between playing and pausing", Player.CanPlayPause)
}

// Play starts or resumes playback; a player already playing stays so.
func (s *Service) Play(ctx context.Context, busName string) error {
	return s.transport(ctx, busName, "Play", "play", func(p Player) bool { return p.State == StatePlaying || !p.RefusesPlay })
}

// Pause pauses playback; a player already paused stays so.
func (s *Service) Pause(ctx context.Context, busName string) error {
	return s.transport(ctx, busName, "Pause", "pause", func(p Player) bool { return p.State == StatePaused || !p.RefusesPause })
}

// Stop implements Source.
func (s *Service) Stop(ctx context.Context, busName string) error {
	return s.transport(ctx, busName, "Stop", "stop", func(Player) bool { return true })
}

// Next implements Source.
func (s *Service) Next(ctx context.Context, busName string) error {
	return s.transport(ctx, busName, "Next", "go to a next track", func(p Player) bool { return p.CanGoNext })
}

// Previous implements Source.
func (s *Service) Previous(ctx context.Context, busName string) error {
	return s.transport(ctx, busName, "Previous", "go to a previous track", func(p Player) bool { return p.CanGoPrevious })
}

// SetPosition implements Source: SetPosition on the current track id,
// the NoTrack path when the player publishes none. A player ignores a
// position past the end of the track, so that is dbusx.ErrInvalidArgs.
func (s *Service) SetPosition(ctx context.Context, busName string, pos time.Duration) error {
	p, err := s.control(busName)
	if err != nil {
		return err
	}
	if !p.CanSeek {
		return p.cannot("seek")
	}
	if p.Length > 0 && pos > p.Length {
		return dbusx.ErrInvalidArgs.Errorf("%v is past the end of the track, which is %v long", pos, p.Length)
	}
	track := mpris2.NoTrack
	if p.TrackID != "" && dbus.ObjectPath(p.TrackID).IsValid() {
		track = dbus.ObjectPath(p.TrackID)
	}
	return s.call(ctx, p, "SetPosition", track, pos.Microseconds())
}

// ToggleLoop implements Source: the None, Track, Playlist cycle.
func (s *Service) ToggleLoop(ctx context.Context, busName string) error {
	p, err := s.control(busName)
	if err != nil {
		return err
	}
	next, ok := p.Loop.Next()
	if !ok {
		return p.cannot("loop")
	}
	return s.writeLoop(ctx, p, next)
}

// SetLoop sets the LoopStatus property; LoopUnsupported is
// dbusx.ErrInvalidArgs.
func (s *Service) SetLoop(ctx context.Context, busName string, mode LoopMode) error {
	if mode == LoopUnsupported {
		return dbusx.ErrInvalidArgs.Errorf("a player cannot be set to no loop mode")
	}
	p, err := s.control(busName)
	if err != nil {
		return err
	}
	if p.Loop == LoopUnsupported {
		return p.cannot("loop")
	}
	return s.writeLoop(ctx, p, mode)
}

func (s *Service) writeLoop(ctx context.Context, p controlled, mode LoopMode) error {
	return s.setProp(ctx, p, "LoopStatus", loopModes.of(mode).mpris)
}

// ToggleShuffle implements Source.
func (s *Service) ToggleShuffle(ctx context.Context, busName string) error {
	return s.shuffle(ctx, busName, func(now ShuffleMode) bool { return now == ShuffleOff })
}

// SetShuffle sets the Shuffle property.
func (s *Service) SetShuffle(ctx context.Context, busName string, on bool) error {
	return s.shuffle(ctx, busName, func(ShuffleMode) bool { return on })
}

func (s *Service) shuffle(ctx context.Context, busName string, on func(now ShuffleMode) bool) error {
	p, err := s.control(busName)
	if err != nil {
		return err
	}
	if p.Shuffle == ShuffleUnsupported {
		return p.cannot("shuffle")
	}
	return s.setProp(ctx, p, "Shuffle", on(p.Shuffle))
}

// Position implements Source. A player that answers without one is
// dbusx.ErrUnavailable: its own error would read as a mistake of who asks.
func (s *Service) Position(ctx context.Context, busName string) (time.Duration, error) {
	if _, err := s.lookup(busName); err != nil {
		return 0, err
	}
	v, err := dbusx.Get[dbus.Variant](ctx, s.conn.Object(busName, mpris2.Path), mpris2.PlayerInterface, "Position")
	if _, answered := errors.AsType[dbus.Error](err); answered && !dbusx.Gone(err) {
		return 0, dbusx.ErrUnavailable.Errorf("%s does not tell its position: %v", busName, err)
	}
	if err != nil {
		return 0, err
	}
	at, err := variantMicros(v)
	if err != nil {
		return 0, fmt.Errorf("the position of %s: %w", busName, err)
	}
	return at, nil
}

// Players word some values in more than one type; each of these reads the
// ones that are met.

func variantString(v dbus.Variant) (string, error) {
	if path, ok := v.Value().(dbus.ObjectPath); ok {
		return string(path), nil
	}
	return dbusx.VariantAs[string](v)
}

func variantStringArray(v dbus.Variant) ([]string, error) {
	if one, ok := v.Value().(string); ok {
		return []string{one}, nil
	}
	return dbusx.VariantAs[[]string](v)
}

// variantMicros reads an MPRIS microsecond count; zero for anything
// non-positive.
func variantMicros(v dbus.Variant) (time.Duration, error) {
	switch value := v.Value().(type) {
	case uint64:
		return intconv.Duration(value, time.Microsecond), nil
	case int32:
		return intconv.Duration(max(value, 0), time.Microsecond), nil
	}
	value, err := dbusx.VariantAs[int64](v)
	return intconv.Duration(max(value, 0), time.Microsecond), err
}

// volumePercent is an MPRIS volume, where 1 is 100 percent; zero for
// anything that is not a positive number.
func volumePercent(share float64) float64 {
	if share > 0 && !math.IsInf(share, 1) {
		return share * 100
	}
	return 0
}
