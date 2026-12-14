package search

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
)

// fakeDrives is the removable drives, recording what was asked.
type fakeDrives struct {
	mu      sync.Mutex
	drives  []Drive
	err     error
	reads   int
	holders []string
	busy    bool
	calls   []string
}

func (f *fakeDrives) Drives(context.Context) ([]Drive, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return slices.Clone(f.drives), f.err
}

func (f *fakeDrives) do(what, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.drives, func(d Drive) bool { return d.Key == key }) {
		return ErrDriveGone
	}
	if f.busy && what != "mount" {
		return &DriveBusyError{Holders: f.holders, Err: errors.New("target is busy")}
	}
	f.calls = append(f.calls, what+" "+key)
	return nil
}

func (f *fakeDrives) Mount(_ context.Context, key string) (string, error) {
	if err := f.do("mount", key); err != nil {
		return "", err
	}
	return "/run/media/me/" + key, nil
}

func (f *fakeDrives) Unmount(_ context.Context, key string) error { return f.do("unmount", key) }
func (f *fakeDrives) Eject(_ context.Context, key string) error   { return f.do("eject", key) }

var (
	stickDrive = Drive{Key: "STICK", Label: "STICK", Size: "16 GB", MountPoint: "/run/media/me/STICK"}
	cardDrive  = Drive{Key: "CARD", Label: "Camera card"}
)

func driveRows(t *testing.T, f *fakeDrives, env Env, want ...string) (*DrivesSource, *sink) {
	t.Helper()
	p := NewDrives(f, env)
	s := &sink{}
	e := start(t, s, nil, p)
	e.SetQuery("drive", 1)
	untilHas(t, s, want...)
	return p, s
}

func TestADrivesActionsFollowWhetherItIsMounted(t *testing.T) {
	f := &fakeDrives{drives: []Drive{stickDrive, cardDrive}}
	ran := &spawned{}
	p, s := driveRows(t, f, ran.env(), "STICK", "Camera card")
	stick, card := *rowTitled(t, s.last(), "STICK").Entry, *rowTitled(t, s.last(), "Camera card").Entry
	if want := i18n.T("launcher-drive-subtitle", i18n.Str("size", "16 GB"), i18n.Str("where", "/run/media/me/STICK")); stick.Subtitle != want {
		t.Errorf("subtitle %q, want %q", stick.Subtitle, want)
	}
	if card.Subtitle != i18n.T("launcher-drive-not-mounted") {
		t.Errorf("an unmounted drive's subtitle %q", card.Subtitle)
	}
	open, eject := i18n.T("launcher-action-open-in-files"), i18n.T("launcher-action-eject")
	if got, want := actionTitles(p.Actions(stick)), []string{open, i18n.T("launcher-action-unmount"), eject}; !slices.Equal(got, want) {
		t.Errorf("a mounted drive's actions %q, want %q", got, want)
	}
	if got, want := actionTitles(p.Actions(card)), []string{open, i18n.T("launcher-action-mount"), eject}; !slices.Equal(got, want) {
		t.Errorf("an unmounted drive's actions %q, want %q", got, want)
	}
	if o := p.Actions(stick)[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("open: %#v", o)
	}
	if o := p.Actions(card)[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("open unmounted: %#v", o)
	}
	if want := []string{"/run/media/me/STICK", "/run/media/me/CARD"}; !slices.Equal(ran.opened, want) {
		t.Errorf("opened %q, want %q: a mounted drive where it is, an unmounted one once mounted", ran.opened, want)
	}
	if want := []string{"mount CARD"}; !slices.Equal(f.calls, want) {
		t.Errorf("asked %q, want only the unmounted drive mounted", f.calls)
	}
	for _, a := range []Action{p.Actions(stick)[1], p.Actions(card)[1], p.Actions(stick)[2]} {
		if o := a.Run(context.Background()); o != (Close{}) {
			t.Errorf("%s: %#v", a.Title, o)
		}
	}
	if want := []string{"mount CARD", "unmount STICK", "mount CARD", "eject STICK"}; !slices.Equal(f.calls, want) {
		t.Errorf("asked %q, want %q", f.calls, want)
	}
	if f.reads != 1 {
		t.Errorf("the drives were read %d times for one panel, want once", f.reads)
	}
}

func TestABusyDriveNamesWhatHoldsIt(t *testing.T) {
	f := &fakeDrives{drives: []Drive{stickDrive}, busy: true, holders: []string{"bash", "vlc"}}
	p, s := driveRows(t, f, Env{}, "STICK")
	stick := *rowTitled(t, s.last(), "STICK").Entry
	o, ok := actionTitled(t, p.Actions(stick), i18n.T("launcher-action-eject")).Run(context.Background()).(Failed)
	if !ok || o.Summary != i18n.T("launcher-drive-busy", i18n.Str("drive", "STICK"), i18n.Str("holders", "bash, vlc")) {
		t.Fatalf("a busy eject = %#v, want what holds it named", o)
	}
	f.holders = nil
	o, ok = actionTitled(t, p.Actions(stick), i18n.T("launcher-action-unmount")).Run(context.Background()).(Failed)
	if !ok || o.Summary != i18n.T("launcher-drive-busy-unseen", i18n.Str("drive", "STICK")) {
		t.Fatalf("a busy unmount nothing visible holds = %#v", o)
	}
	if len(f.calls) != 0 {
		t.Errorf("a busy drive was %q", f.calls)
	}
}

func TestADriveUnpluggedSinceItWasListedSaysSo(t *testing.T) {
	f := &fakeDrives{drives: []Drive{cardDrive}}
	ran := &spawned{}
	p, s := driveRows(t, f, ran.env(), "Camera card")
	card := *rowTitled(t, s.last(), "Camera card").Entry
	f.drives = nil
	for _, a := range p.Actions(card) {
		o, ok := a.Run(context.Background()).(Failed)
		if !ok || !errors.Is(o.Err, ErrDriveGone) || o.Summary != i18n.T("launcher-drive-gone", i18n.Str("drive", "Camera card")) {
			t.Errorf("%s on an unplugged drive = %#v", a.Title, o)
		}
	}
	if len(ran.opened) != 0 {
		t.Errorf("opened %q for an unplugged drive", ran.opened)
	}
}

func TestDrivesThatCannotBeReadOfferNothing(t *testing.T) {
	s := &sink{}
	e := start(t, s, nil, NewDrives(&fakeDrives{err: errors.New("no UDisks2")}, Env{}))
	e.SetQuery("drive", 1)
	until(t, s)
	s = &sink{}
	e = start(t, s, nil, NewDrives(&fakeDrives{}, Env{}))
	e.SetQuery("drive", 1)
	until(t, s)
}
