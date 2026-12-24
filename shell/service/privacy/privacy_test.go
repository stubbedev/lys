package privacy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/waittest"
)

func source(index uint32, name string, monitor bool) pulse.InputDevice {
	var d pulse.InputDevice
	d.Key, d.Name, d.Description = pulse.DeviceKey{Index: index, Type: pulse.DeviceInput}, name, name
	if monitor {
		d.MonitorOfSink = pulse.IndexOf(1)
	}
	return d
}

func record(index, device, pid uint32, app string) pulse.AudioStream {
	return pulse.AudioStream{Key: pulse.StreamKey{Index: index, Type: pulse.StreamRecord}, DeviceIndex: device, PID: pid, ApplicationName: app, Name: "capture"}
}

func TestMicUsersAreTheAppsRecordingAMicrophone(t *testing.T) {
	sources := []pulse.InputDevice{source(10, "Built-in Microphone", false), source(11, "Monitor of Speakers", true)}
	meter := record(5, 10, 300, "pavucontrol")
	meter.Name = peakDetectName
	paused := record(6, 10, 400, "Recorder")
	paused.Corked = true
	streams := []pulse.AudioStream{
		record(3, 10, 100, "Firefox"),
		record(2, 11, 200, "OBS"),
		meter,
		paused,
		record(7, 10, 999, identity.Name),
		{Key: pulse.StreamKey{Index: 8, Type: pulse.StreamPlayback}, DeviceIndex: 10, ApplicationName: "Music"},
		{Key: pulse.StreamKey{Index: 1, Type: pulse.StreamRecord}, DeviceIndex: 10, Binary: "arecord", Muted: true},
	}
	got := MicUsers(streams, sources, 999)
	var names []string
	for _, u := range got {
		names = append(names, u.Name)
	}
	if !slices.Equal(names, []string{"arecord", "Firefox"}) {
		t.Fatalf("mic users %v, want arecord and Firefox alone", names)
	}
	if !got[0].Muted || got[1].Source != "Built-in Microphone" {
		t.Errorf("users %+v", got)
	}
	if MicUsers(streams[1:2], sources, 999) != nil {
		t.Error("a monitor recording counts as the microphone")
	}
}

// quietWindow is how long a test watches for a /proc scan that must not
// happen.
const quietWindow = 3 * probeWindow

// scansOf counts the scans of the cameras it stands for.
type scansOf struct {
	*Cameras
	scans atomic.Int32
}

func (s *scansOf) scan() (bool, error) {
	s.scans.Add(1)
	return s.Cameras.scan()
}

// watchCounted follows the cameras of a fresh device directory with one
// video node, held by processes under proc.
func watchCounted(t *testing.T, proc string) (c *scansOf, node string) {
	t.Helper()
	dev := t.TempDir()
	node = filepath.Join(dev, "video0")
	touch(t, node)
	cameras, err := openCameras(dev, proc, os.Getuid(), unnamed)
	if err != nil {
		t.Fatal(err)
	}
	c = &scansOf{Cameras: cameras}
	c.follow(c)
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	return c, node
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func openNode(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func closeNode(t *testing.T, f *os.File) {
	t.Helper()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// wantScans waits for what happened to be over and checks how often it
// scanned /proc.
func (s *scansOf) wantScans(t *testing.T, what string, most int32) {
	t.Helper()
	time.Sleep(quietWindow)
	if got := s.scans.Swap(0); got > most {
		t.Errorf("%s scanned /proc %d times, want at most %d", what, got, most)
	}
}

func (s *scansOf) wantHeld(t *testing.T, node string) {
	t.Helper()
	waittest.Until(t, func() bool {
		users := s.Users()
		return len(users) == 1 && users[0].PID == os.Getpid() && users[0].Device == node && users[0].Name != ""
	}, "this process to be reported on "+node)
}

func (s *scansOf) wantFree(t *testing.T) {
	t.Helper()
	waittest.Until(t, func() bool { return len(s.Users()) == 0 }, "nobody to be reported on a camera")
}

func TestCamerasFollowOpensAndClosesOfTheVideoNodes(t *testing.T) {
	c, node := watchCounted(t, kernfs.Proc)
	ticks, stop := c.Subscribe()
	defer stop()
	c.wantScans(t, "nothing happening", 0)

	f := openNode(t, node)
	waittest.For(t, ticks, "a tick for the open")
	c.wantHeld(t, node)
	c.wantScans(t, "one open", 1)
	closeNode(t, f)
	waittest.For(t, ticks, "a tick for the close")
	c.wantFree(t)
	c.wantScans(t, "one close", 1)
}

func TestOtherDevicesDoNotScanTheCameras(t *testing.T) {
	c, node := watchCounted(t, kernfs.Proc)
	dev := filepath.Dir(node)
	for _, name := range []string{"sda1", "null", "media0"} {
		touch(t, filepath.Join(dev, name))
		closeNode(t, openNode(t, filepath.Join(dev, name)))
		if err := os.Remove(filepath.Join(dev, name)); err != nil {
			t.Fatal(err)
		}
	}
	c.wantScans(t, "other devices coming, being opened and going", 0)
}

func TestACloseThatLeavesTheHoldersHoldingDoesNotScan(t *testing.T) {
	c, node := watchCounted(t, kernfs.Proc)
	f, second := openNode(t, node), openNode(t, node)
	c.wantHeld(t, node)
	c.wantScans(t, "two opens by one process", 3)
	closeNode(t, second)
	c.wantScans(t, "closing one of two", 0)
	c.wantHeld(t, node)
	closeNode(t, f)
	c.wantFree(t)
}

// An unplugged camera's node is made anew when it is back: it is
// another inode, which the watch on the old one says nothing of.
func TestACameraPluggedInLaterOrAgainIsFollowed(t *testing.T) {
	c, node := watchCounted(t, kernfs.Proc)
	for _, at := range []string{node, filepath.Join(filepath.Dir(node), "video1")} {
		if err := os.Remove(at); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		c.wantScans(t, "a free camera going", 0)
		touch(t, at)
		time.Sleep(quietWindow)
		f := openNode(t, at)
		c.wantHeld(t, at)
		closeNode(t, f)
		c.wantFree(t)
		c.wantScans(t, "a camera coming, opened and closed", 5)
	}
}

func TestACameraThisUserIsGrantedLaterIsFollowed(t *testing.T) {
	c, node := watchCounted(t, kernfs.Proc)
	second := filepath.Join(filepath.Dir(node), "video1")
	if err := os.WriteFile(second, nil, 0o000); err != nil {
		t.Fatal(err)
	}
	time.Sleep(quietWindow)
	if err := os.Chmod(second, 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(quietWindow)
	f := openNode(t, second)
	c.wantHeld(t, second)
	closeNode(t, f)
	c.wantFree(t)
}

// told is the names of the video nodes the device directory told of
// since it was last asked.
func told(t *testing.T, c *Cameras) []string {
	t.Helper()
	var names []string
	for _, w := range []*fsd.Watcher{c.entries, c.access} {
		if err := w.Flush(func(ev fsd.Event) { names = append(names, filepath.Base(ev.Path)) }); err != nil {
			t.Fatal(err)
		}
	}
	return names
}

func TestTheKernelTellsOfPermissionsOnlyWhileACameraIsDenied(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root is denied no camera")
	}
	dev := t.TempDir()
	null, camera := filepath.Join(dev, "null"), filepath.Join(dev, "video0")
	touch(t, null)
	touch(t, camera)
	c, err := openCameras(dev, t.TempDir(), os.Getuid(), unnamed)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	change := func(path string, mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	wantTold := func(what string, want ...string) {
		t.Helper()
		if got := told(t, c); !slices.Equal(got, want) {
			t.Errorf("%s: told of %q, want %q", what, got, want)
		}
	}
	rescan := func() {
		t.Helper()
		if _, err := c.scan(); err != nil {
			t.Fatal(err)
		}
	}

	later := filepath.Join(dev, "video1")
	change(null, 0o640)
	if err := os.WriteFile(later, nil, 0o000); err != nil {
		t.Fatal(err)
	}
	wantTold("every camera is watched", "video1")

	rescan()
	change(later, 0o600)
	wantTold("a camera was denied", "video1")

	rescan()
	change(null, 0o600)
	change(later, 0o640)
	if err := os.Remove(camera); err != nil {
		t.Fatal(err)
	}
	wantTold("every camera is watched again", "video0")
}

func TestAnUnpluggedCameraIsHeldByNobody(t *testing.T) {
	c, node := watchCounted(t, kernfs.Proc)
	f := openNode(t, node)
	defer closeNode(t, f)
	c.wantHeld(t, node)
	if err := os.Remove(node); err != nil {
		t.Fatal(err)
	}
	c.wantFree(t)
}

// fakeHolders says who was found and what is asked of it, on a fake
// clock.
type fakeHolders struct {
	scanned []time.Duration
	started time.Time
	found   bool
	gone    bool
	asked   int
}

func (f *fakeHolders) scan() (bool, error) {
	f.scanned = append(f.scanned, time.Since(f.started))
	return f.found, nil
}

func (f *fakeHolders) left() bool {
	f.asked++
	return f.gone
}

func TestSightsScanAtOnceAndABurstOnceMore(t *testing.T) {
	opened, closed := sight{opened: true, held: true}, sight{closed: true}
	burst := make([]sight, 0, 20)
	for range 10 {
		burst = append(burst, opened, closed)
	}
	for name, tc := range map[string]struct {
		holders fakeHolders
		sights  []sight
		scans   []time.Duration
		asked   int
	}{
		"an open that finds its holder": {
			holders: fakeHolders{found: true},
			sights:  []sight{opened},
			scans:   []time.Duration{0},
		},
		"an open whose holder is not there yet": {
			sights: []sight{opened},
			scans:  []time.Duration{0, probeWindow},
		},
		"an open closed again": {
			sights: []sight{opened, closed},
			scans:  []time.Duration{0},
			asked:  1,
		},
		"ten opens and closes": {
			sights: burst,
			scans:  []time.Duration{0, probeWindow},
		},
		"ten opens and closes, then an open": {
			holders: fakeHolders{found: true},
			sights:  append(slices.Clone(burst), opened),
			scans:   []time.Duration{0, probeWindow},
		},
		"a holder closing": {
			holders: fakeHolders{gone: true},
			sights:  []sight{closed},
			scans:   []time.Duration{0},
			asked:   1,
		},
		"a close that leaves the holders": {
			sights: []sight{closed},
			asked:  1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := tc.holders
				h.started = time.Now()
				done, sights := make(chan struct{}), make(chan sight)
				go followSights(done, sights, &h)
				for _, s := range tc.sights {
					sights <- s
				}
				time.Sleep(time.Hour)
				close(done)
				synctest.Wait()
				if !slices.Equal(h.scanned, tc.scans) || h.asked != tc.asked {
					t.Errorf("scanned at %v and asked the holders %d times, want %v and %d", h.scanned, h.asked, tc.scans, tc.asked)
				}
			})
		})
	}
}

func TestWhatTheEventsOfTheCamerasSay(t *testing.T) {
	for name, tc := range map[string]struct{ got, want sight }{
		"a node opened":                {nodeSight(fsd.Open), sight{opened: true, held: true}},
		"a node closed after writing":  {nodeSight(fsd.CloseWrite), sight{closed: true}},
		"a node closed after reading":  {nodeSight(fsd.CloseNoWrite), sight{closed: true}},
		"a node made":                  {entrySight(fsd.Create), sight{opened: true}},
		"a node's permissions changed": {entrySight(fsd.Attrib), sight{opened: true}},
		"a node gone":                  {entrySight(fsd.Delete), sight{closed: true}},
		"events lost":                  {faultSight(fmt.Errorf("read: %w", fsd.ErrOverflow)), sight{opened: true, closed: true, held: true}},
		"an error that lost no events": {faultSight(errors.New("broke")), sight{}},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %+v, want %+v", name, tc.got, tc.want)
		}
	}
}

func TestScanCamerasSkipsOtherUsersAndNoDevices(t *testing.T) {
	if users, err := ScanCameras(kernfs.Proc, os.Getuid(), nil, unnamed); err != nil || users != nil {
		t.Errorf("no devices: %v, %v", users, err)
	}
	dev := filepath.Join(t.TempDir(), "video0")
	if err := os.WriteFile(dev, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(dev)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if users, err := ScanCameras(kernfs.Proc, os.Getuid()+1, []string{dev}, unnamed); err != nil || len(users) != 0 {
		t.Errorf("another uid's view: %v, %v", users, err)
	}
	if _, err := ScanCameras(filepath.Join(t.TempDir(), "missing"), 0, []string{dev}, unnamed); err == nil {
		t.Error("a missing /proc is no error")
	}
}

func fakeProcess(t *testing.T, procRoot string, pid int, device, cmdline, comm string) {
	t.Helper()
	dir := filepath.Join(procRoot, strconv.Itoa(pid))
	if err := os.MkdirAll(filepath.Join(dir, "fd"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(device, filepath.Join(dir, "fd", "3")); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"cmdline": cmdline, "comm": comm + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func unnamed(appID string) (string, string) { return appID, "" }

func TestACameraUserIsNamedAsItWasStartedNotByItsTruncatedComm(t *testing.T) {
	proc := t.TempDir()
	device := filepath.Join(t.TempDir(), "video0")
	fakeProcess(t, proc, 10, device, "/nix/store/x-firefox/bin/firefox\x00--name\x00firefox\x00", ".firefox-wrappe")
	fakeProcess(t, proc, 11, device, "/nix/store/y-zoom/bin/zoom-video-conferencing\x00", "zoom-video-conf")
	fakeProcess(t, proc, 12, device, "", "exiting")
	var asked []string
	describe := func(appID string) (string, string) {
		asked = append(asked, appID)
		if appID == "firefox" {
			return "Firefox", "firefox"
		}
		return appID, ""
	}
	users, err := ScanCameras(proc, os.Getuid(), []string{device}, describe)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"firefox", "zoom-video-conferencing", "exiting"}; !slices.Equal(asked, want) {
		t.Errorf("described %q, want each camera user once by the name it was started under, %q", asked, want)
	}
	var names []string
	for _, u := range users {
		names = append(names, u.Name)
	}
	if want := []string{"Firefox", "zoom-video-conferencing", "exiting"}; !slices.Equal(names, want) {
		t.Errorf("camera users named %q, want %q: the desktop entry's name, else argv[0], and comm only without a command line", names, want)
	}
}
