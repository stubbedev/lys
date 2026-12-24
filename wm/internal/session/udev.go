package session

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/uaccess"
	"github.com/stubbedev/lys/lib/udevmonitor"
	"github.com/stubbedev/lys/wm/internal/loop"
)

const (
	DefaultSeat = "seat0"
)

type Subsystem string

const (
	DRM         Subsystem = "drm"
	Input       Subsystem = "input"
	PowerSupply Subsystem = "power_supply"
)

type UdevDevice struct {
	Subsystem  Subsystem
	Syspath    string
	Devnode    string
	Device     Device
	Properties map[string]string
}

func (d UdevDevice) Seat() string {
	if s := d.Properties["ID_SEAT"]; s != "" {
		return s
	}
	return DefaultSeat
}

type Action string

const (
	Add      Action = "add"
	Remove   Action = "remove"
	Change   Action = "change"
	Overflow Action = "overflow"
)

type UdevEvent struct {
	Action Action
	UdevDevice
}

func parseProperties(lines [][]byte, sep byte, props map[string]string) {
	for _, line := range lines {
		k, v, ok := bytes.Cut(line, []byte{sep})
		if ok && len(k) > 0 {
			props[string(k)] = string(v)
		}
	}
}

func device(subsystem Subsystem, syspath string, props map[string]string) (UdevDevice, bool, error) {
	if subsystem == PowerSupply {
		return UdevDevice{Subsystem: subsystem, Syspath: syspath, Properties: props}, true, nil
	}
	name, ok := props["DEVNAME"]
	if !ok {
		return UdevDevice{}, false, nil
	}
	major, errMaj := strconv.ParseUint(props["MAJOR"], 10, 32)
	minor, errMin := strconv.ParseUint(props["MINOR"], 10, 32)
	if err := errors.Join(errMaj, errMin); err != nil {
		return UdevDevice{}, false, fmt.Errorf("session: %s has device number %s:%s: %w", syspath, props["MAJOR"], props["MINOR"], err)
	}
	if !strings.HasPrefix(name, "/") {
		name = kernfs.Dev + "/" + name
	}
	if subsystem == Input && !strings.HasPrefix(name, "/dev/input/event") {
		return UdevDevice{}, false, nil
	}
	return UdevDevice{
		Subsystem: subsystem, Syspath: syspath, Devnode: name,
		Device: Device{Major: uint32(major), Minor: uint32(minor)}, Properties: props,
	}, true, nil
}

func udevDatabase(dbDir string, d Device, props map[string]string) error {
	f, err := os.Open(filepath.Join(dbDir, fmt.Sprintf("c%d:%d", d.Major, d.Minor))) //nolint:gosec // a path in the udev database named by a device number
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("session: read the udev database: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if prop, ok := bytes.CutPrefix(sc.Bytes(), []byte("E:")); ok {
			parseProperties([][]byte{prop}, '=', props)
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("session: read the udev database for %d:%d: %w", d.Major, d.Minor, err)
	}
	return nil
}

type Roots struct {
	Sys, UdevData string
}

func SystemRoots() Roots {
	return Roots{Sys: kernfs.Sys, UdevData: uaccess.SystemRoots.Data}
}

func Enumerate(roots Roots, seat string, subsystems ...Subsystem) ([]UdevDevice, error) {
	var out []UdevDevice
	for _, sub := range subsystems {
		dir := filepath.Join(roots.Sys, "class", string(sub))
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("session: list %s: %w", dir, err)
		}
		for _, e := range entries {
			syspath, err := filepath.EvalSymlinks(filepath.Join(dir, e.Name()))
			if err != nil {
				return nil, fmt.Errorf("session: resolve %s: %w", e.Name(), err)
			}
			if info, err := os.Stat(syspath); err != nil || !info.IsDir() {
				if err != nil {
					return nil, fmt.Errorf("session: stat %s: %w", syspath, err)
				}
				continue
			}
			uevent, err := os.ReadFile(filepath.Join(syspath, "uevent"))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("session: read %s/uevent: %w", syspath, err)
			}
			props := map[string]string{}
			parseProperties(bytes.Split(uevent, []byte{'\n'}), '=', props)
			d, ok, err := device(sub, syspath, props)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			if err := udevDatabase(roots.UdevData, d.Device, props); err != nil {
				return nil, err
			}
			if d.Seat() == seat {
				out = append(out, d)
			}
		}
	}
	slices.SortFunc(out, func(a, b UdevDevice) int { return strings.Compare(a.Devnode, b.Devnode) })
	return out, nil
}

var errNotUdev = errors.New("session: not a udev device event")

func parseUdevMessage(msg []byte, sysRoot string) (UdevEvent, error) {
	block, err := udevmonitor.Properties(msg)
	if errors.Is(err, udevmonitor.ErrNotUdev) {
		return UdevEvent{}, errNotUdev
	}
	if err != nil {
		return UdevEvent{}, fmt.Errorf("session: %w", err)
	}
	props := map[string]string{}
	parseProperties(bytes.Split(block, []byte{0}), '=', props)
	d, ok, err := device(Subsystem(props["SUBSYSTEM"]), filepath.Join(sysRoot, props["DEVPATH"]), props)
	if err != nil {
		return UdevEvent{}, err
	}
	if !ok {
		return UdevEvent{}, errNotUdev
	}
	return UdevEvent{Action: Action(props["ACTION"]), UdevDevice: d}, nil
}

type UdevFilter struct {
	Seat       string
	Subsystems []Subsystem
}

type Monitor struct {
	fd       int
	src      *loop.Source
	filter   UdevFilter
	sysRoot  string
	trusted  func(from unix.Sockaddr, creds *unix.Ucred) bool
	handle   func(UdevEvent) error
	buf, oob []byte
}

func fromUdevd(from unix.Sockaddr, creds *unix.Ucred) bool {
	nl, ok := from.(*unix.SockaddrNetlink)
	return ok && nl.Groups == udevmonitor.Group && nl.Pid != 0 && creds != nil && creds.Uid == 0
}

func Watch(l *loop.Loop, roots Roots, filter UdevFilter, handle func(UdevEvent) error) (*Monitor, error) {
	names := make([]string, len(filter.Subsystems))
	for i, s := range filter.Subsystems {
		names[i] = string(s)
	}
	fd, err := udevmonitor.Open(names)
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}
	return watch(l, fd, &Monitor{filter: filter, sysRoot: roots.Sys, trusted: fromUdevd, handle: handle})
}

func watch(l *loop.Loop, fd int, m *Monitor) (*Monitor, error) {
	if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_PASSCRED, 1); err != nil {
		return nil, errors.Join(fmt.Errorf("session: SO_PASSCRED: %w", err), unix.Close(fd))
	}
	m.fd, m.buf, m.oob = fd, make([]byte, udevmonitor.MaxMessage), make([]byte, unix.CmsgSpace(unix.SizeofUcred))
	var err error
	if m.src, err = l.AddFD(fd, loop.Readable, m.read); err != nil {
		return nil, errors.Join(err, unix.Close(fd))
	}
	return m, nil
}

func credentials(oob []byte) *unix.Ucred {
	msgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return nil
	}
	for _, m := range msgs {
		if creds, err := unix.ParseUnixCredentials(&m); err == nil {
			return creds
		}
	}
	return nil
}

func (m *Monitor) read(loop.Events) error {
	for {
		n, oobn, _, from, err := unix.Recvmsg(m.fd, m.buf, m.oob, 0)
		switch {
		case errors.Is(err, unix.EAGAIN):
			return nil
		case errors.Is(err, unix.EINTR):
			continue
		case errors.Is(err, unix.ENOBUFS):
			if err := m.handle(UdevEvent{Action: Overflow}); err != nil {
				return err
			}
			continue
		case err != nil:
			return fmt.Errorf("session: read udev events: %w", err)
		}
		if !m.trusted(from, credentials(m.oob[:oobn])) {
			continue
		}
		ev, err := parseUdevMessage(m.buf[:n], m.sysRoot)
		if errors.Is(err, errNotUdev) {
			continue
		}
		if err != nil {
			return err
		}
		if !slices.Contains(m.filter.Subsystems, ev.Subsystem) || ev.Subsystem != PowerSupply && ev.Seat() != m.filter.Seat {
			continue
		}
		if err := m.handle(ev); err != nil {
			return err
		}
	}
}

func (m *Monitor) Close() error {
	return errors.Join(m.src.Remove(), unix.Close(m.fd))
}
