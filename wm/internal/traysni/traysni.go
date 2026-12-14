// Package traysni shows the X tray icons lys-wm docks as StatusNotifierItems:
// each icon gets a session bus connection of its own, exports the item at
// /StatusNotifierItem and registers it with the StatusNotifierWatcher, so a
// bar that hosts StatusNotifierItems shows it beside the rest. The item leaves
// the bus with its connection when the icon leaves the tray.
package traysni

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/wm/internal/xwayland"
)

const (
	watcherName  = "org.kde.StatusNotifierWatcher"
	watcherPath  = "/StatusNotifierWatcher"
	watcherIface = "org.kde.StatusNotifierWatcher"
	itemIface    = "org.kde.StatusNotifierItem"
	itemPath     = dbus.ObjectPath("/StatusNotifierItem")
)

const busTimeout = 5 * time.Second

var (
	newIcon    = dbusx.NewSignal[struct{}](itemIface, "NewIcon")
	newTitle   = dbusx.NewSignal[struct{}](itemIface, "NewTitle")
	newToolTip = dbusx.NewSignal[struct{}](itemIface, "NewToolTip")
)

type Host struct {
	report func(error)
}

func New(report func(error)) *Host {
	return &Host{report: report}
}

type pixmap struct {
	Width, Height int32
	Data          []byte
}

type toolTip struct {
	IconName    string
	Pixmaps     []pixmap
	Title       string
	Description string
}

type changes uint8

const (
	titleChanged changes = 1 << iota
	iconChanged
)

type item struct {
	host    *Host
	press   func(xwayland.TrayButton)
	mu      sync.Mutex
	id      string
	title   string
	pixmap  pixmap
	pending changes
	changed chan struct{}
	done    chan struct{}
	close   sync.Once
}

func (h *Host) Dock(icon xwayland.TrayIcon, press func(xwayland.TrayButton)) xwayland.TrayItem {
	it := &item{host: h, press: press, id: icon.ID, title: icon.Title, pixmap: pixmapOf(icon), changed: make(chan struct{}, 1), done: make(chan struct{})}
	go it.run()
	return it
}

func pixmapOf(icon xwayland.TrayIcon) pixmap {
	img := icon.Image
	size := img.Rect.Size()
	data := make([]byte, 0, 4*size.X*size.Y)
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			p := img.Pix[img.PixOffset(x, y):]
			data = append(data, p[3], p[0], p[1], p[2])
		}
	}
	return pixmap{Width: int32(size.X), Height: int32(size.Y), Data: data} //nolint:gosec // tray icons are a few pixels
}

func (it *item) Update(icon xwayland.TrayIcon) {
	p := pixmapOf(icon)
	it.mu.Lock()
	if icon.Title != it.title {
		it.pending |= titleChanged
	}
	it.pending |= iconChanged
	it.id, it.title, it.pixmap = icon.ID, icon.Title, p
	it.mu.Unlock()
	select {
	case it.changed <- struct{}{}:
	default:
	}
}

func (it *item) Close() {
	it.close.Do(func() { close(it.done) })
}

func (it *item) describe() string {
	it.mu.Lock()
	defer it.mu.Unlock()
	return it.id
}

func (it *item) run() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-it.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		if ctx.Err() == nil {
			it.host.report(fmt.Errorf("traysni: show tray icon %s: %w", it.describe(), err))
		}
		return
	}
	defer it.hangUp(conn)
	if err := it.serve(ctx, conn); err != nil {
		if ctx.Err() == nil {
			it.host.report(fmt.Errorf("traysni: show tray icon %s: %w", it.describe(), err))
		}
		<-it.done
		return
	}
	for {
		select {
		case <-it.done:
			return
		case <-it.changed:
			if err := it.announce(conn); err != nil {
				it.host.report(fmt.Errorf("traysni: tray icon %s changed: %w", it.describe(), err))
			}
		}
	}
}

func (it *item) hangUp(conn *dbus.Conn) {
	if err := conn.Close(); err != nil {
		it.host.report(fmt.Errorf("traysni: take tray icon %s off the session bus: %w", it.describe(), err))
	}
}

func (it *item) serve(ctx context.Context, conn *dbus.Conn) error {
	if _, err := dbusx.Export(conn, itemPath, dbusx.Interface{
		Name: itemIface, Methods: methods{it}, Properties: it.properties(),
		Signals: []dbusx.SignalDecl{newIcon, newTitle, newToolTip},
	}); err != nil {
		return err
	}
	names := conn.Names()
	if len(names) == 0 {
		return errors.New("the session bus gave the connection no name")
	}
	call, cancel := context.WithTimeout(ctx, busTimeout)
	defer cancel()
	err := conn.Object(watcherName, watcherPath).CallWithContext(call, watcherIface+".RegisterStatusNotifierItem", 0, names[0]).Err
	if derr, ok := errors.AsType[dbus.Error](err); ok && derr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" {
		return nil
	}
	if err != nil {
		return fmt.Errorf("register with %s: %w", watcherName, err)
	}
	return nil
}

func (it *item) announce(conn *dbus.Conn) error {
	it.mu.Lock()
	pending := it.pending
	it.pending = 0
	it.mu.Unlock()
	var errs []error
	if pending&titleChanged != 0 {
		errs = append(errs, newTitle.Emit(conn, itemPath, struct{}{}), newToolTip.Emit(conn, itemPath, struct{}{}))
	}
	if pending&iconChanged != 0 {
		errs = append(errs, newIcon.Emit(conn, itemPath, struct{}{}))
	}
	return errors.Join(errs...)
}

func (it *item) locked(read func() any) func() any {
	return func() any {
		it.mu.Lock()
		defer it.mu.Unlock()
		return read()
	}
}

func (it *item) properties() dbusx.Getters {
	return dbusx.Getters{
		"Category":   func() any { return "ApplicationStatus" },
		"Status":     func() any { return "Active" },
		"IconName":   func() any { return "" },
		"ItemIsMenu": func() any { return false },
		"Id":         it.locked(func() any { return it.id }),
		"Title":      it.locked(func() any { return it.title }),
		"IconPixmap": it.locked(func() any { return []pixmap{it.pixmap} }),
		"ToolTip":    it.locked(func() any { return toolTip{Title: it.title, Pixmaps: []pixmap{}} }),
	}
}

type methods struct {
	it *item
}

func (m methods) Activate(_, _ int32) *dbus.Error {
	m.it.press(xwayland.TrayButtonLeft)
	return nil
}

func (m methods) SecondaryActivate(_, _ int32) *dbus.Error {
	m.it.press(xwayland.TrayButtonMiddle)
	return nil
}

func (m methods) ContextMenu(_, _ int32) *dbus.Error {
	m.it.press(xwayland.TrayButtonRight)
	return nil
}

func (m methods) Scroll(delta int32, orientation string) *dbus.Error {
	b, err := scrollButton(delta, orientation)
	if err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	m.it.press(b)
	return nil
}

func scrollButton(delta int32, orientation string) (xwayland.TrayButton, error) {
	vertical := strings.EqualFold(orientation, "vertical")
	switch {
	case !vertical && !strings.EqualFold(orientation, "horizontal"):
		return 0, fmt.Errorf("scroll orientation %q is neither vertical nor horizontal", orientation)
	case delta == 0:
		return 0, errors.New("a scroll of 0 moves nowhere")
	case vertical && delta > 0:
		return xwayland.TrayScrollUp, nil
	case vertical:
		return xwayland.TrayScrollDown, nil
	case delta > 0:
		return xwayland.TrayScrollLeft, nil
	}
	return xwayland.TrayScrollRight, nil
}
