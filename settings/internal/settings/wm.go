package settings

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

const (
	wmToggleType = "WmToggle"
	wmToggleOn   = "on"
	wmToggleOff  = "off"
)

// wmBackend is lys-wm's config as the rows see it: the config file's keys, the
// runtime overrides over them, the edits still on their way to the overrides,
// and how the last change went. Edits leave the loop one batch at a time, since
// each is checked by lys-wm and reloaded.
type wmBackend struct {
	k         *kit
	file      *wmconfig.File
	schema    *wmconfig.Schema
	builtIn   map[string]any
	tree      map[string]any
	exists    bool
	overrides map[string]any
	// merged is the overrides over the config, as lys-wm reads it, and
	// normals its keys' values as their editors expect them, kept until
	// the files change; read is the files' stamp they were read at,
	// parses how many times they were, and readOnly why the overrides
	// cannot be written then.
	merged  map[string]any
	normals map[string]any
	// baseNormals are the keys' values under the overrides, and
	// defaults their defaults, as their editors expect them: the one kept
	// until the files change, the other for good, normalised as the
	// backend opens, off the loop, so no page's first frame pays for it.
	baseNormals map[string]any
	defaults    map[string]any
	read        wmconfig.Stamp
	readOK      bool
	parses      int
	readOnly    error
	pending     []wmconfig.Edit
	busy        bool
	// notice is what the status line says.
	notice wmNotice
}

// wmNotice is what a lys-wm page's status line says: summary, in the
// app's words, as kind shows it, with err, the failure behind it, in
// the line's detail. The zero wmNotice, with no summary, says nothing.
type wmNotice struct {
	kind    cardStateKind
	summary string
	err     error
}

// failed is whether the notice says something failed.
func (n wmNotice) failed() bool { return n.kind.failed() }

// showOn shows the notice on s.
func (n wmNotice) showOn(s *stateParts) {
	if n.failed() {
		s.Error(n.summary, n.err, nil)
		return
	}
	s.Note(n.summary, n.err)
}

// errWMOpening is lys-wm's config still being opened off the loop: a page
// built meanwhile is built again once it lands.
var errWMOpening = errors.New("settings: lys-wm's config is still being read")

// wmBackend is lys-wm's config, opened once per process off the loop: its
// schema and built-in config come from the lys-wm installed, which does
// not change under a running window. Until it lands the answer is
// errWMOpening, and the page being built is marked to be built again. The
// files are read again once per page build, and parsed only when they
// changed since. A part of a page that asks for it follows the whole of it.
func (k *kit) wmBackend() (*wmBackend, error) {
	k.store.log.note(wmConfig, "")
	if k.wm == nil && k.wmErr == nil {
		k.openWM()
	}
	switch {
	case k.wm != nil:
		if k.wmReadIn != k.builds {
			k.wm.reread()
			k.wmReadIn = k.builds
		}
		return k.wm, nil
	case k.wmErr != nil:
		return nil, k.wmErr
	}
	if k.page != nil {
		k.page.awaitsWM = true
	}
	return nil, errWMOpening
}

// openWM opens lys-wm's config off the loop through k.wmConfigured, once: a
// second call while it runs, or after it landed, starts nothing.
func (k *kit) openWM() {
	if k.wmOpening || k.wm != nil || k.wmErr != nil {
		return
	}
	k.wmOpening = true
	wm := k.wmConfigured
	type opened struct {
		w   *wmBackend
		err error
	}
	asyncAlways(k, func() opened {
		w, err := openWM(k, wm)
		return opened{w, err}
	}, func(o opened) {
		k.wmOpening = false
		k.wm, k.wmErr, k.wmReadIn = o.w, o.err, k.builds
		if k.onWMOpened != nil {
			k.onWMOpened()
		}
	})
}

func openWM(k *kit, wm wmconfig.LysWM) (*wmBackend, error) {
	file, err := wmconfig.Open(os.Getenv, wm)
	if err != nil {
		return nil, err
	}
	schema, err := file.Schema()
	if err != nil {
		return nil, err
	}
	data, err := file.BuiltIn()
	if err != nil {
		return nil, err
	}
	builtIn, err := wmconfig.Tree(data)
	if err != nil {
		return nil, fmt.Errorf("lys-wm's built-in config: %w", err)
	}
	w := &wmBackend{k: k, file: file, schema: schema, builtIn: builtIn, normals: map[string]any{}, baseNormals: map[string]any{}, defaults: map[string]any{}}
	for _, keys := range schema.Leaves() {
		w.normalDefault(keys)
	}
	w.take(readWM(file, w.read, w.readOK))
	return w, nil
}

func wmPath(path string) []string { return strings.Split(path, ".") }

// wmRead is the config and override files as one read found them: fresh
// says they were read whole, their stamp having moved since the read
// before; err is why they could not be read.
type wmRead struct {
	stamp     wmconfig.Stamp
	stamped   bool
	fresh     bool
	tree      map[string]any
	exists    bool
	overrides map[string]any
	readOnly  error
	err       error
}

// readWM reads the config and override files, whole only when their stamp
// moved since last; it touches nothing but the files, so it runs on or
// off the loop.
func readWM(file *wmconfig.File, last wmconfig.Stamp, lastOK bool) wmRead {
	stamp, stampErr := file.Stamp()
	if stampErr == nil && lastOK && stamp == last {
		return wmRead{stamp: stamp, stamped: true}
	}
	tree, exists, err := file.Read()
	if err != nil {
		return wmRead{err: err}
	}
	overrides, err := file.Overrides()
	if err != nil {
		return wmRead{err: err}
	}
	return wmRead{stamp: stamp, stamped: stampErr == nil, fresh: true, tree: tree, exists: exists, overrides: overrides, readOnly: file.Writable()}
}

// reread reads the config and override files again, parsing them only
// when their stamp moved since they were last read.
func (w *wmBackend) reread() { w.take(readWM(w.file, w.read, w.readOK)) }

// take makes r what the rows read.
func (w *wmBackend) take(r wmRead) {
	t := locale.T()
	if r.err != nil {
		w.show(wmNotice{kind: stateError, summary: t.Get("wm-status-unreadable"), err: r.err})
		return
	}
	if r.fresh {
		opening, before, over := w.merged == nil, w.base(), w.overrides
		existed := w.exists
		w.tree, w.exists, w.overrides = r.tree, r.exists, r.overrides
		w.merged = wmconfig.Merge(w.base(), w.overrides)
		clear(w.normals)
		clear(w.baseNormals)
		w.read, w.readOK = r.stamp, r.stamped
		w.readOnly = r.readOnly
		w.parses++
		switch {
		case opening:
		case existed != w.exists:
			w.k.wmChanges.Add(config.ChangesOf(""))
		default:
			w.k.wmChanges.Add(config.ChangesOf(changedPaths(changedPaths(nil, "", before, w.base()), "", over, w.overrides)...))
		}
	}
	if w.readOnly != nil {
		w.show(wmNotice{kind: stateUnavailable, summary: t.Get("wm-status-read-only"), err: w.readOnly})
	}
}

// changedPaths is paths and the dot path, under at, of every value that is not
// the same in was and in now.
func changedPaths(paths []string, at string, was, now map[string]any) []string {
	both := maps.Clone(was)
	if both == nil {
		both = map[string]any{}
	}
	maps.Copy(both, now)
	for key := range both {
		path := key
		if at != "" {
			path = at + "." + key
		}
		before, held := was[key]
		after, holds := now[key]
		beforeTable, wasTable := before.(map[string]any)
		afterTable, isTable := after.(map[string]any)
		switch {
		case wasTable && isTable:
			paths = changedPaths(paths, path, beforeTable, afterTable)
		case held != holds || !reflect.DeepEqual(before, after):
			paths = append(paths, path)
		}
	}
	return paths
}

// wmNoticePath stands among the paths of lys-wm's config for the notice,
// which a part that shows it reads.
const wmNoticePath = "notice of the last change"

func (w *wmBackend) show(n wmNotice) {
	w.notice = n
	w.k.wmChanges.Add(config.ChangesOf(wmNoticePath))
}

func (w *wmBackend) shownNotice() wmNotice {
	w.k.store.log.note(wmConfig, wmNoticePath)
	return w.notice
}

// notApplied says an edit lys-wm's config did not take, err why; nothing
// for nil.
func (w *wmBackend) notApplied(err error) {
	if err != nil {
		w.show(wmNotice{kind: stateError, summary: locale.T().Get("wm-status-not-applied"), err: err})
	}
}

// edit queues changes that land in one write; an edit of the same key still
// queued is replaced, so dragging a value through ten steps writes one file.
// How it went is the notice's to say (settled).
func (w *wmBackend) edit(edits ...wmconfig.Edit) {
	for _, e := range edits {
		w.pending = slices.DeleteFunc(w.pending, func(old wmconfig.Edit) bool { return slices.Equal(old.Path, e.Path) })
		w.pending = append(w.pending, e)
	}
	w.flush()
}

func (w *wmBackend) flush() {
	if w.busy || len(w.pending) == 0 {
		return
	}
	w.busy = true
	batch := slices.Clone(w.pending)
	file, last, lastOK := w.file, w.read, w.readOK
	type outcome struct {
		applied wmconfig.Applied
		err     error
		read    wmRead
	}
	asyncAlways(w.k, func() outcome {
		applied, err := file.Apply(batch)
		return outcome{applied, err, readWM(file, last, lastOK)}
	}, func(r outcome) {
		w.busy = false
		w.pending = slices.DeleteFunc(w.pending, func(e wmconfig.Edit) bool {
			return slices.ContainsFunc(batch, func(b wmconfig.Edit) bool { return reflect.DeepEqual(b, e) })
		})
		for _, e := range batch {
			w.k.wmChanges.Add(config.ChangesOf(strings.Join(e.Path, ".")))
		}
		w.settled(r.applied, r.err, r.read)
		w.flush()
	})
}

// settled shows how a batch of edits went, read the files as they stand
// after it.
func (w *wmBackend) settled(applied wmconfig.Applied, err error, read wmRead) {
	w.show(wmNotice{})
	w.take(read)
	switch {
	case err != nil:
		w.notApplied(err)
	case applied.Reload == wmconfig.NotRunning:
		w.show(wmNotice{kind: stateEmpty, summary: locale.T().Get("wm-status-not-running")})
	case applied.Refused() != nil:
		w.show(wmNotice{kind: stateEmpty, summary: locale.T().Get("wm-status-partly-applied"), err: applied.Refused()})
	}
	if w.k.onWMChange != nil {
		w.k.onWMChange()
	}
}

// wmStatus is the line over a lys-wm page saying why a change did not land, or
// that the file cannot take any.
type wmStatus struct {
	*inlineState
	w *wmBackend
}

func newWMStatus(k *kit, w *wmBackend) *wmStatus {
	s := &wmStatus{inlineState: k.inlineState(), w: w}
	s.root.claim(s)
	s.root.AddClass("wm-status")
	s.refresh()
	return s
}

func (s *wmStatus) refresh() { s.w.shownNotice().showOn(s.stateParts) }

// checker asks lys-wm whether it would take path set to a value
// over the overrides and the edits still queued, without writing it: the
// work runs off the loop and says why lys-wm would not.
func (w *wmBackend) checker(path string) func(v any) func() error {
	return func(v any) func() error { return w.checkEdits(wmconfig.Edit{Path: wmPath(path), Value: v}) }
}

// checkEdits is the work asking lys-wm whether it would take edits, landing
// together, over the overrides and the edits still queued.
func (w *wmBackend) checkEdits(edits ...wmconfig.Edit) func() error {
	queued := slices.DeleteFunc(slices.Clone(w.pending), func(e wmconfig.Edit) bool {
		return slices.ContainsFunc(edits, func(n wmconfig.Edit) bool { return slices.Equal(e.Path, n.Path) })
	})
	all := append(queued, edits...)
	return func() error { return w.file.Check(all) }
}
