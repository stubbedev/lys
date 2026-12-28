package files

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/files/internal/locale"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// kind is what an operation does, as its progress and its failure
// say.
type kind uint8

const (
	copying kind = iota + 1
	moving
	deleting
	trashing
	emptying
	undoing
	redoing
	extracting
	compressing
	browsing
)

type messages struct {
	progress string
	failed   func(err error) string
	archive  bool
}

func always(id string) func(error) string { return func(error) string { return id } }

var kinds = [...]messages{
	copying:     {progress: "files-progress-copy", failed: always("files-copy-failed")},
	moving:      {progress: "files-progress-move", failed: always("files-move-failed")},
	deleting:    {progress: "files-progress-delete", failed: always("files-delete-failed")},
	trashing:    {progress: "files-progress-trash", failed: always("files-trash-failed")},
	emptying:    {progress: "files-progress-empty", failed: always("files-empty-failed")},
	undoing:     {progress: "files-progress-undo", failed: always("files-undo-failed")},
	redoing:     {progress: "files-progress-redo", failed: always("files-redo-failed")},
	extracting:  {progress: "files-progress-extract", failed: extractFailure, archive: true},
	compressing: {progress: "files-progress-compress", failed: always("files-compress-failed"), archive: true},
	browsing:    {progress: "files-progress-browse", failed: extractFailure, archive: true},
}

// progress says how far an operation is at p: the files done of the
// total, or the archive name it extracts or makes.
func (k kind) progress(name string, p fileops.Progress) string {
	tr, m := locale.T(), kinds[k]
	if m.archive {
		return tr.Get(m.progress, i18n.Str("name", name))
	}
	return tr.Get(m.progress, i18n.Str("done", tr.Integer(p.Files)), i18n.Str("of", tr.Integer(p.TotalFiles)))
}

// failed is the message an operation that stopped on err shows, naming
// the archive name an extraction or a compression makes or reads.
func (k kind) failed(name string, err error) string {
	tr, m := locale.T(), kinds[k]
	if m.archive {
		return tr.Get(m.failed(err), i18n.Str("name", name))
	}
	return tr.Get(m.failed(err))
}

// task is an operation running in the background: a fileops.Job, or
// an archive's extraction or compression.
type task interface {
	Wait() (*fileops.Undo, error)
	Cancel()
}

// The responses of the conflict dialog.
const (
	answerSkip     = "skip"
	answerKeepBoth = "keep-both"
	answerReplace  = "replace"
)

// actionOf is the action a conflict response takes; Cancel skips, and
// cancels the operation.
var actionOf = map[string]fileops.Action{
	answerSkip: fileops.Skip, answerKeepBoth: fileops.KeepBoth, answerReplace: fileops.Replace, app.ResponseCancel: fileops.Skip,
}

// jobs are the operations running and the panel that shows them.
type jobs struct {
	f       *Files
	panel   *widget.Box
	running []*job
	wg      sync.WaitGroup
}

func newJobs(f *Files) *jobs {
	panel := widget.NewBox(widget.Column, 0, 0)
	panel.AddClass("files-jobs")
	panel.SetVisible(false)
	return &jobs{f: f, panel: panel}
}

// work is an operation to run: begin starts it as kind, about the
// file name for the kinds whose messages name one; done hears what
// undoes it once it succeeded, or stopped after doing some of it;
// handled, when set, hears an error that was no cancel and says
// whether it took care of it, else the failure is shown.
type work struct {
	kind    kind
	name    string
	begin   func(fileops.Observer) task
	done    func(*fileops.Undo)
	handled func(error) bool
}

// job is one operation running: its row in the panel, and what it
// last reported off the loop.
type job struct {
	work
	js       *jobs
	j        task
	row      *widget.Box
	entry    *widget.ContextMenu
	label    *widget.Label
	bar      *widget.ProgressBar
	stop     chan struct{}
	stopOnce sync.Once
	mu       sync.Mutex
	latest   fileops.Progress
	queued   bool
	// dismiss takes down the conflict dialog showing, nil for none.
	dismiss func()
}

// start runs op as k, showing its progress until it ends; done hears
// what undoes it once it succeeded, or stopped after doing some of it.
func (js *jobs) start(k kind, op fileops.Op, done func(*fileops.Undo)) {
	js.run(work{kind: k, begin: func(obs fileops.Observer) task { return fileops.Start(op, obs) }, done: done})
}

// run runs w, showing its progress until it ends.
func (js *jobs) run(w work) {
	f := js.f
	jb := &job{work: w, js: js, stop: make(chan struct{})}
	jb.row = filebrowser.Section(widget.Row, "files-job")
	jb.label = widget.NewLabel(widget.TextFace{Font: f.cfg.Browser.Font, Px: widgets.TextPx(styling.Body, 1)}, jb.kind.progress(jb.name, fileops.Progress{}), 0)
	jb.label.SetEllipsize(widget.EllipsizeEnd)
	jb.bar = widget.NewProgressBar(0)
	stop := widget.NewAction("cancel", func() {
		jb.closeDialog()
		jb.cancel()
	})
	cancelLabel := locale.T().Get("files-cancel")
	cancel := widget.NewButton(widget.NewLabel(widget.TextFace{Font: f.cfg.Browser.Font, Px: widgets.TextPx(styling.Body, 1)}, cancelLabel, 0), 0, 0)
	cancel.AddClass("files-job-cancel", css.Ghost)
	cancel.BindAction(stop)
	jb.row.AppendAligned(jb.label, true, widget.AlignCenter)
	jb.row.AppendAligned(jb.bar, true, widget.AlignCenter)
	jb.row.AppendAligned(cancel, false, widget.AlignCenter)
	jb.entry = widget.NewContextMenu(f.cfg.Browser.Font, jb.row, widget.ActionItem(cancelLabel, stop))
	js.panel.Append(jb.entry, false)
	js.panel.SetVisible(true)
	js.running = append(js.running, jb)
	jb.j = jb.begin(jb)
	js.wg.Go(func() {
		undo, err := jb.j.Wait()
		f.cfg.Host.Invoke(func() { js.finish(jb, undo, err) })
	})
}

// finish takes a job's row down and tells how it ended: an error that
// was no cancel says so, and what can be undone is kept.
func (js *jobs) finish(jb *job, undo *fileops.Undo, err error) {
	jb.closeDialog()
	js.panel.Remove(jb.entry)
	js.running = slices.DeleteFunc(js.running, func(r *job) bool { return r == jb })
	js.panel.SetVisible(len(js.running) > 0)
	if err != nil && !errors.Is(err, context.Canceled) && (jb.handled == nil || !jb.handled(err)) {
		log.Printf("files: %v", err)
		js.f.cfg.Host.Toast(jb.kind.failed(jb.name, err), nil)
	}
	if jb.done != nil && (err == nil || undo != nil) {
		jb.done(undo)
	}
}

// cancelAll cancels every operation running.
func (js *jobs) cancelAll() {
	for _, jb := range js.running {
		jb.cancel()
	}
}

// wait waits for every operation started to end.
func (js *jobs) wait() { js.wg.Wait() }

// cancel stops the job, answering a conflict it waits on.
func (jb *job) cancel() {
	jb.stopOnce.Do(func() { close(jb.stop) })
	jb.j.Cancel()
}

// Progress implements fileops.Observer: the row shows the latest
// report once the loop gets to it.
func (jb *job) Progress(p fileops.Progress) {
	jb.mu.Lock()
	jb.latest = p
	queue := !jb.queued
	jb.queued = true
	jb.mu.Unlock()
	if queue {
		jb.js.f.cfg.Host.Invoke(jb.show)
	}
}

// show puts the latest report in the row.
func (jb *job) show() {
	jb.mu.Lock()
	p := jb.latest
	jb.queued = false
	jb.mu.Unlock()
	jb.label.SetText(jb.kind.progress(jb.name, p))
	jb.bar.SetValue(fraction(p))
}

// fraction is how far p is: by bytes when it moves any, else by files.
func fraction(p fileops.Progress) float64 {
	switch {
	case p.TotalBytes > 0:
		return float64(p.Bytes) / float64(p.TotalBytes)
	case p.TotalFiles > 0:
		return float64(p.Files) / float64(p.TotalFiles)
	}
	return 0
}

// Resolve implements fileops.Observer: it asks on the loop, and waits
// for the answer or the job's cancel.
func (jb *job) Resolve(c fileops.Conflict) fileops.Resolution {
	answer := make(chan fileops.Resolution, 1)
	jb.js.f.cfg.Host.Invoke(func() { jb.ask(c, answer) })
	select {
	case r := <-answer:
		return r
	case <-jb.stop:
		return fileops.Resolution{Action: fileops.Skip}
	}
}

// ask shows the conflict dialog: skip, keep both or replace, for this
// conflict or every later one of the job; Cancel cancels the job.
func (jb *job) ask(c fileops.Conflict, answer chan<- fileops.Resolution) {
	select {
	case <-jb.stop:
		return
	default:
	}
	f := jb.js.f
	all := widget.NewCheckButton(false)
	all.SetChild(widget.NewLabel(widget.TextFace{Font: f.cfg.Browser.Font, Px: widgets.TextPx(styling.Body, 1)}, locale.T().Get("files-conflict-all"), 0))
	all.AddClass("files-conflict-all")
	body := "files-conflict-file"
	if c.TargetIsDir {
		body = "files-conflict-folder"
	}
	jb.dismiss = f.cfg.Host.Ask(Question{
		Title:   locale.T().Get("files-conflict-title", i18n.Str("name", vfs.Base(c.Target)), i18n.Str("folder", vfs.Base(vfs.Dir(c.Target)))),
		Body:    locale.T().Get(body),
		Content: all,
		Buttons: []app.DialogButton{
			{Label: locale.T().Get("files-cancel"), Response: app.ResponseCancel, Role: app.ButtonRoleCancel},
			{Label: locale.T().Get("files-skip"), Response: answerSkip},
			{Label: locale.T().Get("files-keep-both"), Response: answerKeepBoth},
			{Label: locale.T().Get("files-replace"), Response: answerReplace, Role: app.ButtonRoleDefault, Appearance: app.AppearanceDestructive},
		},
		Default: answerReplace, Cancel: app.ResponseCancel,
		Answer: func(response string) {
			jb.dismiss = nil
			a, ok := actionOf[response]
			if !ok || response == app.ResponseCancel {
				jb.cancel()
			}
			if !ok {
				a = fileops.Skip
			}
			answer <- fileops.Resolution{Action: a, All: all.Checked()}
		},
	})
}

// closeDialog takes the conflict dialog down.
func (jb *job) closeDialog() {
	if jb.dismiss != nil {
		jb.dismiss()
		jb.dismiss = nil
	}
}

// pushUndo keeps u, of an operation just done, as the last thing to undo;
// what was undone before it can no longer be done again.
func (f *Files) pushUndo(u *fileops.Undo) {
	if u != nil {
		f.undos, f.redos = append(f.undos, u), nil
	}
}

// undo reverses the last copy, move, rename or trash (Ctrl+Z); with
// none it says so.
func (f *Files) undo() {
	if len(f.undos) == 0 {
		f.cfg.Host.Toast(locale.T().Get("files-nothing-to-undo"), nil)
		return
	}
	f.runUndo(f.undos[len(f.undos)-1])
}

// runUndo reverses u and drops it from what can be undone.
func (f *Files) runUndo(u *fileops.Undo) {
	i := slices.Index(f.undos, u)
	if i < 0 {
		return
	}
	f.undos = slices.Delete(f.undos, i, i+1)
	f.jobs.start(undoing, u, func(again *fileops.Undo) {
		if again != nil {
			f.redos = append(f.redos, again)
		}
	})
}

// redo does what was undone last again (Ctrl+Shift+Z, Ctrl+Y); with
// nothing undone it says so.
func (f *Files) redo() {
	if len(f.redos) == 0 {
		f.cfg.Host.Toast(locale.T().Get("files-nothing-to-redo"), nil)
		return
	}
	last := len(f.redos) - 1
	again := f.redos[last]
	f.redos = f.redos[:last]
	f.jobs.start(redoing, again, func(u *fileops.Undo) {
		if u != nil {
			f.undos = append(f.undos, u)
		}
	})
}
