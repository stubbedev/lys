// Package privacy follows what records the user: the applications
// capturing a microphone, from the audio server's record streams, and
// the processes holding a camera open, from the opens and closes of the
// video devices and a /proc scan when that says a holder may have come or
// gone.
package privacy

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/service/pulse"
)

// MicUser is one application recording a microphone.
type MicUser struct {
	Stream pulse.StreamKey
	// Name is the application's name, else its binary, else the stream's.
	Name   string
	Icon   string
	Muted  bool
	Source string
}

// peakDetectName is the stream name level meters (pavucontrol and its
// kin) give the streams that only read a source's peak.
const peakDetectName = "Peak detect"

// MicUsers are the record streams that capture a microphone: running,
// attached to a source that is not a sink's monitor, not a level
// meter's peak stream, and not opened by the process self (lys-shell's
// own recorder and visualizer).
func MicUsers(streams []pulse.AudioStream, sources []pulse.InputDevice, self uint32) []MicUser {
	byIndex := make(map[uint32]pulse.InputDevice, len(sources))
	for _, s := range sources {
		byIndex[s.Key.Index] = s
	}
	var out []MicUser
	for _, st := range streams {
		src, ok := byIndex[st.DeviceIndex]
		switch {
		case st.Key.Type != pulse.StreamRecord, st.Corked, !ok, src.IsMonitor(),
			st.Name == peakDetectName, self != 0 && st.PID == self:
			continue
		}
		name := cmp.Or(st.ApplicationName, st.Binary, st.Name)
		out = append(out, MicUser{Stream: st.Key, Name: name, Icon: st.Properties["application.icon_name"], Muted: st.Muted, Source: cmp.Or(src.Description, src.Name)})
	}
	slices.SortStableFunc(out, func(a, b MicUser) int { return cmp.Compare(a.Stream.Index, b.Stream.Index) })
	return out
}

// CameraUser is one process holding a camera open.
type CameraUser struct {
	PID    int
	Name   string
	Device string
}

// ScanCameras lists the processes of uid under procRoot (/proc) with
// one of devices open, by reading their file descriptor links, each
// named by describe from the name it was started under; the processes
// it may not read are someone else's and are skipped.
func ScanCameras(procRoot string, uid int, devices []string, describe func(appID string) (name, icon string)) ([]CameraUser, error) {
	if len(devices) == 0 {
		return nil, nil
	}
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil, fmt.Errorf("privacy: listing %s: %w", procRoot, err)
	}
	var out []CameraUser
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		dir := filepath.Join(procRoot, e.Name())
		info, err := os.Stat(dir)
		if err != nil {
			continue
		}
		if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != uid {
			continue
		}
		device, ok := holding(filepath.Join(dir, "fd"), devices)
		if !ok {
			continue
		}
		binary, ok := startedAs(dir)
		if !ok {
			continue
		}
		name, _ := describe(binary)
		out = append(out, CameraUser{PID: pid, Name: name, Device: device})
	}
	slices.SortFunc(out, func(a, b CameraUser) int { return cmp.Compare(a.PID, b.PID) })
	return out, nil
}

// startedAs is the name a process was started under: the base of its
// argv[0], which wrappers keep and the kernel does not truncate, else,
// without a command line, its comm.
func startedAs(dir string) (string, bool) {
	cmdline, err := os.ReadFile(filepath.Join(dir, "cmdline")) //nolint:gosec // a /proc entry of the user's own process
	if err != nil {
		return "", false
	}
	if argv0, _, _ := strings.Cut(string(cmdline), "\x00"); argv0 != "" {
		return filepath.Base(argv0), true
	}
	comm, err := os.ReadFile(filepath.Join(dir, "comm")) //nolint:gosec // a /proc entry of the user's own process
	if err != nil {
		return "", false
	}
	name := strings.TrimSpace(string(comm))
	return name, name != ""
}

// holding reports the first of devices a process's fd directory links
// to.
func holding(fdDir string, devices []string) (string, bool) {
	fds, err := os.ReadDir(fdDir)
	if err != nil {
		return "", false
	}
	for _, fd := range fds {
		target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
		if err != nil {
			continue
		}
		if slices.Contains(devices, target) {
			return target, true
		}
	}
	return "", false
}

// videoPrefix begins the name of every video4linux node.
const videoPrefix = "video"

// videoDevices lists the video4linux nodes in devDir.
func videoDevices(devDir string) ([]string, error) {
	entries, err := os.ReadDir(devDir)
	if err != nil {
		return nil, fmt.Errorf("privacy: listing %s: %w", devDir, err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), videoPrefix) {
			out = append(out, filepath.Join(devDir, e.Name()))
		}
	}
	return out, nil
}

// Cameras follows which processes hold a camera open. Nothing runs
// between events: the kernel reports opens and closes of the video nodes
// and nodes appearing in the device directory. An open scans /proc at
// once; a close does only when a known holder no longer holds its
// camera, which reading that process alone says. An application probing
// a camera opens and closes it many times in a row, so what comes within
// probeWindow of a scan is one more scan at the end of it.
type Cameras struct {
	devDir, procRoot string
	describe         func(appID string) (name, icon string)
	uid              int
	// nodes follows the opens and closes of each video node, entries the
	// nodes coming and going, and access their permissions, which it
	// follows only while this user may not open one of them (denied): no
	// node can be watched then. Only the scanning goroutine uses denied.
	nodes, entries, access *fsd.Watcher
	denied                 bool
	changes                feed.Tick
	done                   chan struct{}
	closeOnce              sync.Once
	wg                     sync.WaitGroup

	mu    sync.Mutex
	users []CameraUser
}

// probeWindow is how long after a scan the next one waits, and with it
// the longest a camera's use goes unreported.
const probeWindow = 100 * time.Millisecond

// WatchCameras starts following the cameras of devDir (/dev) held by
// uid's processes under procRoot (/proc), named by describe.
func WatchCameras(devDir, procRoot string, uid int, describe func(appID string) (name, icon string)) (*Cameras, error) {
	c, err := openCameras(devDir, procRoot, uid, describe)
	if err != nil {
		return nil, err
	}
	c.follow(c)
	return c, nil
}

func openCameras(devDir, procRoot string, uid int, describe func(appID string) (name, icon string)) (*Cameras, error) {
	c := &Cameras{devDir: devDir, procRoot: procRoot, describe: describe, uid: uid, done: make(chan struct{})}
	var err error
	if c.nodes, err = fsd.New(fsd.WithKinds(fsd.Open, fsd.CloseWrite, fsd.CloseNoWrite)); err != nil {
		return nil, fmt.Errorf("privacy: watching the cameras: %w", err)
	}
	if c.access, err = fsd.New(fsd.WithKinds(fsd.Attrib)); err != nil {
		return nil, errors.Join(fmt.Errorf("privacy: watching the cameras' permissions: %w", err), c.nodes.Close())
	}
	if c.entries, err = fsd.New(fsd.WithPaths(c.videoNodes()), fsd.WithKinds(fsd.Create, fsd.Delete)); err != nil {
		return nil, errors.Join(fmt.Errorf("privacy: watching the cameras: %w", err), c.nodes.Close(), c.access.Close())
	}
	if _, err := c.scan(); err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return c, nil
}

// videoNodes is the pattern of the video nodes of the device directory.
func (c *Cameras) videoNodes() string {
	return fsd.Literal(c.devDir) + "/" + videoPrefix + "*"
}

func (c *Cameras) follow(h holders) {
	sights := make(chan sight)
	c.wg.Go(func() { c.read(sights) })
	c.wg.Go(func() { followSights(c.done, sights, h) })
}

// sight is what a run of events says happened to the camera nodes.
type sight struct {
	// opened: one was opened, or may have been while it was not watched.
	opened bool
	// closed: one was closed or went.
	closed bool
	// held: nothing was closed after the last open.
	held bool
}

func (s sight) then(next sight) sight {
	return sight{opened: s.opened || next.opened, closed: s.closed || next.closed, held: next.held || s.held && !next.closed}
}

// nodeSight is what an open or close of a node says.
func nodeSight(kind fsd.EventKind) sight {
	if kind == fsd.Open {
		return sight{opened: true, held: true}
	}
	return sight{closed: true}
}

// entrySight is what a node coming, going or changing its permissions
// says: one that came may be opened already.
func entrySight(kind fsd.EventKind) sight {
	if kind == fsd.Delete {
		return sight{closed: true}
	}
	return sight{opened: true}
}

// lostSight is what events lost say: anything.
var lostSight = sight{opened: true, closed: true, held: true}

// faultSight is what an error of a watch says: anything when it lost
// events, nothing else.
func faultSight(err error) sight {
	if errors.Is(err, fsd.ErrOverflow) {
		return lostSight
	}
	log.Printf("privacy: following the cameras: %v", err)
	return sight{}
}

// read hands on what the camera nodes' events say until the cameras are
// closed.
func (c *Cameras) read(sights chan<- sight) {
	for {
		var seen sight
		select {
		case <-c.done:
			return
		case ev := <-c.nodes.Events():
			seen = nodeSight(ev.Kind)
		case ev := <-c.entries.Events():
			seen = entrySight(ev.Kind)
		case ev := <-c.access.Events():
			seen = entrySight(ev.Kind)
		case err := <-c.nodes.Errors():
			seen = faultSight(err)
		case err := <-c.entries.Errors():
			seen = faultSight(err)
		case err := <-c.access.Errors():
			seen = faultSight(err)
		}
		if seen == (sight{}) {
			continue
		}
		select {
		case sights <- seen:
		case <-c.done:
			return
		}
	}
}

// holders is who holds the cameras.
type holders interface {
	// scan lists them anew and says whether one was not known.
	scan() (found bool, err error)
	// left says whether a known one no longer holds its camera.
	left() bool
}

// followSights scans for holders as sights call for it until done. An
// open is told of before its descriptor is in the process's table, so
// one that nobody is found to hold and that is not closed since is
// looked for once more.
func followSights(done <-chan struct{}, sights <-chan sight, h holders) {
	window := time.NewTimer(probeWindow)
	window.Stop()
	defer window.Stop()
	var seen sight
	waiting, again := false, false
	for {
		select {
		case <-done:
			return
		case <-window.C:
			waiting = false
		case s := <-sights:
			seen = seen.then(s)
		}
		if waiting {
			continue
		}
		if !seen.opened && (!again || seen.closed) && (!seen.closed || !h.left()) {
			seen, again = sight{}, false
			continue
		}
		found, err := h.scan()
		if err != nil {
			log.Printf("privacy: %v", err)
		}
		again = seen.held && !found
		seen = sight{}
		waiting = true
		window.Reset(probeWindow)
	}
}

// watchNodes watches devices. A node this user may not open cannot be: the
// directory then tells when its permissions change, and only then, since
// udevd sets those of every device it handles an event of.
func (c *Cameras) watchNodes(devices []string) error {
	for {
		denied := false
		for _, d := range devices {
			err := c.nodes.Add(fsd.Literal(d))
			switch {
			case errors.Is(err, fs.ErrPermission):
				denied = true
			case err != nil && !errors.Is(err, fs.ErrNotExist):
				return fmt.Errorf("privacy: watching the cameras: %w", err)
			}
		}
		if denied == c.denied {
			return nil
		}
		follow := c.access.Remove
		if denied {
			follow = c.access.Add
		}
		if err := follow(c.videoNodes()); err != nil {
			return fmt.Errorf("privacy: watching the cameras' permissions: %w", err)
		}
		c.denied = denied
	}
}

// scan watches every video node there is now and lists who holds one.
func (c *Cameras) scan() (found bool, err error) {
	devices, err := videoDevices(c.devDir)
	if err != nil {
		return false, err
	}
	if err := c.watchNodes(devices); err != nil {
		return false, err
	}
	users, err := ScanCameras(c.procRoot, c.uid, devices, c.describe)
	if err != nil {
		return false, err
	}
	c.mu.Lock()
	known := c.users
	c.users = users
	c.mu.Unlock()
	if !slices.Equal(users, known) {
		feed.Notify(&c.changes)
	}
	return slices.ContainsFunc(users, func(u CameraUser) bool { return !slices.Contains(known, u) }), nil
}

func (c *Cameras) left() bool {
	return slices.ContainsFunc(c.Users(), func(u CameraUser) bool {
		_, holds := holding(filepath.Join(c.procRoot, strconv.Itoa(u.PID), "fd"), []string{u.Device})
		return !holds
	})
}

// Users are the processes holding a camera now.
func (c *Cameras) Users() []CameraUser {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.users)
}

// Subscribe ticks when Users changes.
func (c *Cameras) Subscribe() (<-chan struct{}, func()) { return c.changes.Subscribe() }

// Close stops following the cameras.
func (c *Cameras) Close() error {
	c.closeOnce.Do(func() { close(c.done) })
	c.wg.Wait()
	return errors.Join(c.nodes.Close(), c.entries.Close(), c.access.Close())
}
