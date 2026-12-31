package settings

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/login/fprintd"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	statusStage     = "enroll-stage-passed"
	statusCompleted = "enroll-completed"
	statusDuplicate = "enroll-duplicate"
	statusDataFull  = "enroll-data-full"
	statusFailed    = "enroll-failed"
	statusDisconn   = "enroll-disconnected"
	statusUnknown   = "enroll-unknown-error"
)

var fingers = []string{
	"left-little-finger", "left-ring-finger", "left-middle-finger", "left-index-finger", "left-thumb",
	"right-thumb", "right-index-finger", "right-middle-finger", "right-ring-finger", "right-little-finger",
}

func endsEnrolment(status string) bool {
	return slices.Contains([]string{statusCompleted, statusDuplicate, statusDataFull, statusFailed, statusDisconn, statusUnknown}, status)
}

type fprint struct {
	conn   *dbus.Conn
	device sysService
	user   string
}

func openFprint(ctx context.Context, conn *dbus.Conn, user string) (*fprint, error) {
	path, err := fprintd.DefaultDevice(ctx, conn)
	if err != nil {
		return nil, err
	}
	return &fprint{conn: conn, device: sysService{conn: conn, name: fprintd.BusName, iface: fprintd.DeviceIface, path: path}, user: user}, nil
}

func (f *fprint) enrolled(ctx context.Context) ([]string, error) {
	var out []string
	err := f.device.store(ctx, "ListEnrolledFingers", &out, f.user)
	if fprintd.IsError(err, fprintd.ErrorNoEnrolledPrints) {
		return nil, nil
	}
	return out, err
}

func (f *fprint) stages(ctx context.Context) (int, error) {
	props, err := f.device.props(ctx)
	if err != nil {
		return 0, err
	}
	n, _, err := dbusx.Entry[int32](props, "num-enroll-stages")
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, fmt.Errorf("the reader reports %d enrolment stages", n)
	}
	return int(n), nil
}

type enrolment struct {
	Result string `dbus:"result"`
	Done   bool   `dbus:"done"`
}

var enrollStatus = dbusx.NewSignal[enrolment](fprintd.DeviceIface, "EnrollStatus")

func (f *fprint) watch(status func(result string, done bool), failed func(error)) (*dbusx.Watch, error) {
	w, err := dbusx.WatchSignals(context.Background(), f.conn, dbusx.FromOwner(fprintd.BusName), failed,
		dbusx.On(enrollStatus, f.device.path, func(e enrolment, _ dbus.Sequence) error {
			status(e.Result, e.Done)
			return nil
		}))
	if err != nil {
		return nil, fmt.Errorf("follow the reader's enrolment: %w", err)
	}
	return w, nil
}

type enrollRing struct {
	finger                  string
	stages, passed, updates int
}

func (r *enrollRing) set(passed int) {
	r.passed = passed
	r.updates++
}

func (r enrollRing) fraction() float64 { return float64(r.passed) / float64(max(1, r.stages)) }

type fingerprintSection struct {
	onItemGroup
	k         *kit
	fp        *fprint
	fail      func(error)
	enrolled  []string
	rows      *widgets.KeptRows[string, string]
	enrol     *settingRow
	hands     *fingerHands
	progress  *settingRow
	ring      *enrollRing
	hint      string
	cancel    *widget.Button
	deleteAll *insetRow
	note      *insetRow
	state     *cardState
	watch     *dbusx.Watch
	busy      bool
}

// fingerReader is a reader opened for the user: the stages an
// enrolment takes, and the fingers already enrolled.
type fingerReader struct {
	fp       *fprint
	stages   int
	enrolled []string
}

func (p *usersPanel) loadFingerprint() {
	conn, user := p.conn, p.user
	type opened struct {
		reader fingerReader
		err    error
	}
	async(p.k, func() opened {
		ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
		defer cancel()
		fp, err := openFprint(ctx, conn, user)
		if err != nil {
			return opened{err: err}
		}
		stages, err := fp.stages(ctx)
		if err != nil {
			return opened{err: err}
		}
		enrolled, err := fp.enrolled(ctx)
		return opened{fingerReader{fp, stages, enrolled}, err}
	}, func(o opened) {
		if o.err != nil {
			p.noFingerprint(o.err)
			return
		}
		s := newFingerprintSection(p.k, o.reader, func(err error) { p.say(fingerprintProblem(err), err) })
		p.fingerprint = s
		p.root.Append(newSection(p.k, "settings-section-users-fingerprint", s.widget()), false)
	})
}

// noFingerprint says why no finger can be enrolled: no reader, or what
// failed in reaching it. It draws no hands, which would offer nothing.
func (p *usersPanel) noFingerprint(err error) {
	why := p.k.cardState()
	if errors.Is(err, fprintd.ErrNoReader) {
		why.Unavailable(symbolic.Fingerprint, locale.T().Get("settings-fingerprint-no-reader"), nil)
	} else {
		why.Unavailable(symbolic.Fingerprint, locale.T().Get("settings-fingerprint-unavailable"), err)
	}
	p.root.Append(newSection(p.k, "settings-section-users-fingerprint", widget.NewItemGroup(why.widget())), false)
}

func newFingerprintSection(k *kit, r fingerReader, fail func(error)) *fingerprintSection {
	t := locale.T()
	s := &fingerprintSection{k: k, fp: r.fp, fail: fail, enrolled: r.enrolled}
	s.root = rootItemGroup{widget.NewItemGroup(), owned{s}}
	s.rows = widgets.NewKeptRows(func(finger string) string { return finger }, s.enrolledRow)
	s.hands = newFingerHands(k, s.enroll)
	s.hands.SetAccessibleName(t.Get("settings-fingerprint-progress"))
	s.enrol = k.keyRow("settings-fingerprint-enrol")
	s.enrol.SetControl(s.hands, widget.ItemControlWide)
	s.ring = &enrollRing{stages: r.stages}
	s.cancel = k.cancelButton(s.finish)
	s.progress = k.keyRow("settings-fingerprint-progress").withControl(s.cancel)
	deleteAll := gapBox(widget.Row)
	deleteAll.Append(k.destructiveButton(t.Get("settings-fingerprint-delete-all"), s.confirmDeleteAll), false)
	s.deleteAll = newInsetRow(deleteAll)
	s.note = newInsetRow(k.note(t.Get("settings-fingerprint-lock")))
	s.state = k.cardState()
	s.show()
	return s
}

func fingerName(finger string) string {
	return locale.T().Get("settings-fingerprint-" + finger)
}

func (s *fingerprintSection) show() {
	enrolling := ""
	if s.busy {
		enrolling = s.ring.finger
	}
	s.hands.set(s.enrolled, enrolling, s.ring.fraction(), s.busy)
	if len(s.enrolled) == 0 {
		s.state.Empty(symbolic.LockOpen, locale.T().Get("settings-fingerprint-none"))
	} else {
		s.state.Clear()
	}
	s.enrol.SetVisible(s.busy || len(s.enrolled) < len(fingers))
	s.cancel.SetVisible(s.busy)
	s.progress.SetDescription(s.hint)
	s.progress.SetVisible(s.hint != "")
	s.deleteAll.root.SetVisible(!s.busy && len(s.enrolled) > 0)
	enrolled := slices.DeleteFunc(slices.Clone(fingers), func(f string) bool { return !slices.Contains(s.enrolled, f) })
	s.root.SetItems(append(s.rows.Of(enrolled), s.state.widget(), s.enrol, s.progress, s.deleteAll.widget(), s.note.widget())...)
}

func (s *fingerprintSection) enrolledRow(finger string) widgets.KeptRow[string] {
	name := fingerName(finger)
	row := s.k.row(name, "")
	row.AddClass("fingerprint-enrolled")
	label := deleteLabel(finger)
	del := s.k.removeButton("settings-fingerprint-delete", func() { s.confirmDeleteFinger(finger) })
	del.SetTooltip(label)
	del.SetAccessibleName(label)
	row.AddAction(del)
	return widgets.KeptRow[string]{Root: row, Show: func(string) { del.SetEnabled(!s.busy) }}
}

func deleteLabel(finger string) string {
	return locale.T().Get("settings-fingerprint-delete", i18n.Str("finger", fingerName(finger)))
}

func (s *fingerprintSection) say(text string) {
	s.hint = text
	s.show()
}

func (s *fingerprintSection) call(fn func(context.Context) error) {
	async(s.k, func() error {
		_, err := withTimeout(func(ctx context.Context) (struct{}, error) { return struct{}{}, fn(ctx) })
		return err
	}, func(err error) {
		s.fail(err)
		s.reload()
	})
}

// fingerprintProblem is the sentence saying why the reader failed, err
// itself being the detail under it.
func fingerprintProblem(err error) string {
	if fprintd.IsError(err, fprintd.ErrorPermissionDenied) {
		return locale.T().Get("settings-fingerprint-denied")
	}
	return locale.T().Get("settings-fingerprint-reader-failed")
}

func (s *fingerprintSection) reload() {
	fp := s.fp
	async(s.k, func() fingersListing {
		v, err := withTimeout(fp.enrolled)
		return fingersListing{v, err}
	}, func(l fingersListing) {
		if l.err != nil {
			s.fail(l.err)
			return
		}
		s.enrolled = l.names
		s.show()
	})
}

type fingersListing struct {
	names []string
	err   error
}

func (s *fingerprintSection) enroll(finger string) {
	if s.busy {
		return
	}
	watch, err := s.fp.watch(func(result string, done bool) {
		s.k.invoke(func() { s.status(result, done) })
	}, func(err error) {
		s.k.invoke(func() { s.fail(err) })
	})
	if err != nil {
		s.fail(err)
		return
	}
	s.watch, s.busy = watch, true
	s.ring.finger, s.ring.passed, s.ring.updates = finger, 0, 0
	s.say(locale.T().Get("settings-fingerprint-place"))
	fp := s.fp
	async(s.k, func() error {
		_, err := withTimeout(func(ctx context.Context) (struct{}, error) {
			if err := fp.device.call(ctx, "Claim", fp.user); err != nil {
				return struct{}{}, err
			}
			if err := fp.device.call(ctx, "EnrollStart", finger); err != nil {
				return struct{}{}, errors.Join(err, fp.device.call(ctx, "Release"))
			}
			return struct{}{}, nil
		})
		return err
	}, func(err error) {
		if err != nil {
			s.fail(errors.Join(err, s.unwatch()))
			s.say("")
		}
	})
}

func (s *fingerprintSection) status(result string, done bool) {
	if !s.busy {
		return
	}
	t := locale.T()
	switch result {
	case statusStage:
		s.ring.set(s.ring.passed + 1)
	case statusCompleted:
		s.ring.set(s.ring.stages)
	}
	s.hands.set(s.enrolled, s.ring.finger, s.ring.fraction(), s.busy)
	hint := t.Get("settings-fingerprint-place")
	if key := "settings-fingerprint-" + strings.TrimPrefix(result, "enroll-"); t.Has(key) {
		hint = t.Get(key)
	}
	s.hint = hint
	if done || endsEnrolment(result) {
		s.finish()
	}
}

func (s *fingerprintSection) unwatch() error {
	var err error
	if s.watch != nil {
		err = s.watch.Stop()
		s.watch = nil
	}
	s.busy = false
	return err
}

func (s *fingerprintSection) finish() {
	if !s.busy {
		return
	}
	if err := s.unwatch(); err != nil {
		s.fail(err)
	}
	s.show()
	fp := s.fp
	s.call(func(ctx context.Context) error {
		return errors.Join(fp.device.call(ctx, "EnrollStop"), fp.device.call(ctx, "Release"))
	})
}

func (s *fingerprintSection) close() {
	if !s.busy {
		return
	}
	unwatched := s.unwatch()
	fp := s.fp
	_, err := withTimeout(func(ctx context.Context) (struct{}, error) {
		return struct{}{}, errors.Join(fp.device.call(ctx, "EnrollStop"), fp.device.call(ctx, "Release"))
	})
	if err := errors.Join(unwatched, err); err != nil {
		log.Printf("settings: end the fingerprint enrolment: %v", err)
	}
}

func (s *fingerprintSection) confirmDeleteAll() {
	if err := s.k.confirm("delete every fingerprint", "settings-fingerprint-delete-all", s.deleteAllFingers); err != nil {
		s.fail(err)
	}
}

// confirmDeleteFinger asks before deleting finger from the reader.
func (s *fingerprintSection) confirmDeleteFinger(finger string) {
	err := s.k.confirm("delete the fingerprint "+finger, "settings-fingerprint-delete-finger", func() { s.deleteFinger(finger) }, i18n.Str("finger", fingerName(finger)))
	if err != nil {
		s.fail(err)
	}
}

func (s *fingerprintSection) deleteAllFingers() {
	if s.busy {
		return
	}
	s.say("")
	fp := s.fp
	s.call(func(ctx context.Context) error {
		if err := fp.device.call(ctx, "Claim", fp.user); err != nil {
			return err
		}
		err := fp.device.call(ctx, "DeleteEnrolledFingers2")
		return errors.Join(err, fp.device.call(ctx, "Release"))
	})
}

func (s *fingerprintSection) deleteFinger(finger string) {
	if s.busy {
		return
	}
	s.say("")
	fp := s.fp
	s.call(func(ctx context.Context) error {
		if err := fp.device.call(ctx, "Claim", fp.user); err != nil {
			return err
		}
		err := fp.device.call(ctx, "DeleteEnrolledFinger", finger)
		return errors.Join(err, fp.device.call(ctx, "Release"))
	})
}

// fingersEnrolled is how many fingers this user has enrolled on the
// default reader on the system bus systemBus dials,
// fprintd.ErrNoReader without one.
func fingersEnrolled(systemBus func() (*dbus.Conn, error)) (int, error) {
	conn, err := systemBus()
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	return withTimeout(func(ctx context.Context) (int, error) {
		fp, err := openFprint(ctx, conn, "")
		if err != nil {
			return 0, err
		}
		fingers, err := fp.enrolled(ctx)
		return len(fingers), err
	})
}

// fingerprintRow is a switch letting a finger unlock, held back while no
// reader is there or no finger is enrolled, saying which under the row's
// text with a way to enrol one.
var fingerprintRow = withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
	return newFingerprintSwitch(k, slotOf[bool](s))
})

type fingerprintReading struct {
	fingers int
	err     error
}

type fingerprintSwitch struct {
	*toggle
	status *inlineState
	// enrol is the way to enrol a finger, nil while no page enrols one,
	// and under what holds it.
	enrol   *widget.Button
	under   *widget.Box
	reading fingerprintReading
	known   bool
}

func newFingerprintSwitch(k *kit, s slot[bool]) *fingerprintSwitch {
	c := &fingerprintSwitch{toggle: newToggle(k, s), status: k.inlineState(), under: gapBox(widget.Column)}
	c.root.claim(c)
	if enrol, ok := k.pageButton(locale.T().Get("settings-fingerprint-enrol"), usersID); ok {
		c.enrol = enrol
		c.under.AppendAligned(enrol, false, widget.AlignStart)
	}
	async(k, func() fingerprintReading {
		n, err := k.fingers()
		return fingerprintReading{n, err}
	}, func(r fingerprintReading) {
		c.reading, c.known = r, true
		c.fit()
	})
	c.fit()
	return c
}

// detail is what holds the switch back, under the row's text, so it
// never squeezes the description beside the switch.
func (c *fingerprintSwitch) detail() widget.Widget { return c.status.widget() }

// below is the way to enrol a finger, under the row's line, set off from
// its text as a control is.
func (c *fingerprintSwitch) below() widget.Widget { return c.under }

func (c *fingerprintSwitch) ready() bool { return c.reading.err == nil && c.reading.fingers > 0 }

func (c *fingerprintSwitch) fit() {
	t := locale.T()
	r := c.reading
	c.under.SetVisible(c.enrol != nil && c.known && r.err == nil && r.fingers == 0)
	if !c.known {
		c.status.Clear()
		return
	}
	switch {
	case errors.Is(r.err, fprintd.ErrNoReader):
		c.status.Unavailable("", t.Get("settings-fingerprint-no-reader"), nil)
	case r.err != nil:
		c.status.Error(t.Get("settings-fingerprint-unavailable"), r.err, nil)
	case r.fingers == 0:
		c.status.Empty("", t.Get("settings-fingerprint-none"))
	default:
		c.status.Clear()
	}
	c.root.SetEnabled(c.ready() || c.root.On() || (r.err != nil && !errors.Is(r.err, fprintd.ErrNoReader)))
}

func (c *fingerprintSwitch) refresh() {
	c.toggle.refresh()
	c.fit()
}
