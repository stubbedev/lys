// Package powerprofile follows the power profile lys-power publishes on
// the system bus, so lys-wm can save power while the user asked for it.
package powerprofile

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/wm/internal/loop"
)

const callTimeout = 5 * time.Second

type Watcher struct {
	conn    *dbus.Conn
	loop    *loop.Loop
	changed func(saver bool) error
	report  func(error)
	cancel  context.CancelFunc
	watch   *dbusx.Watch

	mu   sync.Mutex
	lost []error

	saver bool
}

func Watch(l *loop.Loop, address string, changed func(saver bool) error, report func(error)) (*Watcher, error) {
	conn, err := dbus.Connect(address)
	if err != nil {
		return nil, fmt.Errorf("powerprofile: connect to the system bus: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &Watcher{conn: conn, loop: l, changed: changed, report: report, cancel: cancel}
	w.watch, err = profile.NewClient(conn).Follow(ctx, func(p profile.Profile) { w.post(p == profile.PowerSaver) }, w.failed)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("powerprofile: %w", err), w.Close())
	}
	return w, nil
}

// Read reports whether lys-power's profile is power-saver now, asked
// once on the system bus at address: what lys-wm lights its outputs for
// before Watch follows the profile. No lys-power, or one that sets no
// profile, is no power saver.
func Read(address string) (bool, error) {
	conn, err := dbus.Connect(address)
	if err != nil {
		return false, fmt.Errorf("powerprofile: connect to the system bus: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	active, err := profile.NewClient(conn).Active(ctx)
	switch {
	case powerbus.Absent(err):
		err = nil
	case err != nil:
		err = fmt.Errorf("powerprofile: %w", err)
	}
	return active == profile.PowerSaver, errors.Join(err, conn.Close())
}

func (w *Watcher) post(saver bool) {
	if err := w.loop.Post(func() error { return w.apply(saver) }); err != nil {
		w.lose(fmt.Errorf("powerprofile: hand %s to the loop: %w", profile.Interface, err))
	}
}

func (w *Watcher) apply(saver bool) error {
	if saver == w.saver {
		return nil
	}
	w.saver = saver
	return w.changed(saver)
}

func (w *Watcher) failed(err error) {
	if powerbus.Absent(err) {
		w.post(false)
		return
	}
	if perr := w.loop.Post(func() error {
		w.report(fmt.Errorf("powerprofile: %w", err))
		return nil
	}); perr != nil {
		w.lose(fmt.Errorf("powerprofile: report %w to the loop: %w", err, perr))
	}
}

func (w *Watcher) lose(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.lost = append(w.lost, err)
}

func (w *Watcher) Close() error {
	w.cancel()
	var errs []error
	if w.watch != nil {
		if err := w.watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			errs = append(errs, fmt.Errorf("powerprofile: %w", err))
		}
	}
	errs = append(errs, w.conn.Close())
	w.mu.Lock()
	defer w.mu.Unlock()
	return errors.Join(append(errs, w.lost...)...)
}
