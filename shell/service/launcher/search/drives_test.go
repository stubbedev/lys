package search

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/urischeme"
)

// fakeDrives is the removable drives, recording what was asked.
type fakeDrives struct {
	mu        sync.Mutex
	drives    []Drive
	phones    []Drive
	err       error
	phonesErr error
	reads     int
	holders   []string
	busy      bool
	calls     []string
}

func (f *fakeDrives) Drives(context.Context) ([]Drive, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return slices.Clone(f.drives), f.err
}

func (f *fakeDrives) Phones(context.Context) ([]Drive, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.phonesErr != nil {
		return nil, f.phonesErr
	}
	return slices.Clone(f.phones), nil
}

func (f *fakeDrives) do(what, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(append(slices.Clone(f.drives), f.phones...), func(d Drive) bool { return d.Key == key }) {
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
	if name, ok := strings.CutPrefix(key, "mtp:"); ok {
		return urischeme.MTP + name + "/", nil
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
	if want := shelllocale.T("launcher-drive-subtitle", i18n.Str("size", "16 GB"), i18n.Str("where", "/run/media/me/STICK")); stick.Subtitle != want {
		t.Errorf("subtitle %q, want %q", stick.Subtitle, want)
	}
	if card.Subtitle != shelllocale.T("launcher-drive-not-mounted") {
		t.Errorf("an unmounted drive's subtitle %q", card.Subtitle)
	}
	open, eject := shelllocale.T("launcher-action-open-in-files"), shelllocale.T("launcher-action-eject")
	if got, want := actionTitles(p.Actions(stick)), []string{open, shelllocale.T("launcher-action-unmount"), eject}; !slices.Equal(got, want) {
		t.Errorf("a mounted drive's actions %q, want %q", got, want)
	}
	if got, want := actionTitles(p.Actions(card)), []string{open, shelllocale.T("launcher-action-mount"), eject}; !slices.Equal(got, want) {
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
	o, ok := actionTitled(t, p.Actions(stick), shelllocale.T("launcher-action-eject")).Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-drive-busy", i18n.Str("drive", "STICK"), i18n.Str("holders", "bash, vlc")) {
		t.Fatalf("a busy eject = %#v, want what holds it named", o)
	}
	f.holders = nil
	o, ok = actionTitled(t, p.Actions(stick), shelllocale.T("launcher-action-unmount")).Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-drive-busy-unseen", i18n.Str("drive", "STICK")) {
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
		if !ok || !errors.Is(o.Err, ErrDriveGone) || o.Summary != shelllocale.T("launcher-drive-gone", i18n.Str("drive", "Camera card")) {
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

func TestTheDrivesSourceOffersMTPPhones(t *testing.T) {
	phone := Drive{Key: "mtp:1-3", Label: "Google Pixel 7", Icon: symbolic.Smartphone}
	camera := Drive{Key: "mtp:1-2", Label: "Canon Digital Camera", Icon: symbolic.Camera, MountPoint: "mtp://1-2/"}
	f := &fakeDrives{phones: []Drive{phone, camera}}
	ran := &spawned{}
	p, s := driveRows(t, f, ran.env(), "Google Pixel 7", "Canon Digital Camera")
	unmounted := *rowTitled(t, s.last(), "Google Pixel 7").Entry
	mounted := *rowTitled(t, s.last(), "Canon Digital Camera").Entry
	if unmounted.Subtitle != shelllocale.T("launcher-drive-not-mounted") {
		t.Errorf("an unmounted phone's subtitle %q", unmounted.Subtitle)
	}
	open, eject := shelllocale.T("launcher-action-open-in-files"), shelllocale.T("launcher-action-eject")
	if got, want := actionTitles(p.Actions(unmounted)), []string{open, shelllocale.T("launcher-action-mount"), eject}; !slices.Equal(got, want) {
		t.Errorf("an unmounted phone's actions %q, want %q", got, want)
	}
	if got, want := actionTitles(p.Actions(mounted)), []string{open, shelllocale.T("launcher-action-unmount"), eject}; !slices.Equal(got, want) {
		t.Errorf("a mounted phone's actions %q, want %q", got, want)
	}
	if o := p.Actions(unmounted)[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("open: %#v", o)
	}
	if o := p.Actions(mounted)[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("open mounted: %#v", o)
	}
	if want := []string{"mtp://1-3/", "mtp://1-2/"}; !slices.Equal(ran.opened, want) {
		t.Errorf("opened %q, want %q", ran.opened, want)
	}
	if want := []string{"mount mtp:1-3"}; !slices.Equal(f.calls, want) {
		t.Errorf("asked %q, want only the unmounted phone mounted", f.calls)
	}
	for _, a := range []Action{p.Actions(mounted)[1], p.Actions(unmounted)[2]} {
		if o := a.Run(context.Background()); o != (Close{}) {
			t.Errorf("%s: %#v", a.Title, o)
		}
	}
	if want := []string{"mount mtp:1-3", "unmount mtp:1-2", "eject mtp:1-3"}; !slices.Equal(f.calls, want) {
		t.Errorf("asked %q, want %q", f.calls, want)
	}
}

func TestAPhoneUnpluggedSinceItWasListedSaysSo(t *testing.T) {
	f := &fakeDrives{phones: []Drive{{Key: "mtp:1-3", Label: "Google Pixel 7"}}}
	ran := &spawned{}
	p, s := driveRows(t, f, ran.env(), "Google Pixel 7")
	row := *rowTitled(t, s.last(), "Google Pixel 7").Entry
	f.phones = nil
	for _, a := range p.Actions(row) {
		o, ok := a.Run(context.Background()).(Failed)
		if !ok || !errors.Is(o.Err, ErrDriveGone) || o.Summary != shelllocale.T("launcher-drive-gone", i18n.Str("drive", "Google Pixel 7")) {
			t.Errorf("%s on an unplugged phone = %#v", a.Title, o)
		}
	}
}
