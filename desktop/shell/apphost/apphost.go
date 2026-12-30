// Package apphost is the window an application shows itself in, as its views
// ask it for toasts, dialogs, popovers and the clipboard.
package apphost

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	shortcutsWidth  = 480
	shortcutsHeight = 560
	answerYes       = "yes"
)

// Labels are the names of the buttons a Host adds.
type Labels struct {
	Undo, Cancel, Close string
	// NoSettings says that Settings did not open.
	NoSettings string
}

// Confirmation asks before what cannot be undone.
type Confirmation struct {
	Title, Body, Verb string
	Yes               func()
}

// Host shows what a window's views ask for. Win is nil until the window opens;
// Open opens it for a toast that comes before.
type Host struct {
	App    *app.Application
	Win    *app.Window
	Font   render.Font
	Labels Labels
	Open   func() error

	work sync.WaitGroup
}

// Wait waits for what Spawn started.
func (h *Host) Wait() { h.work.Wait() }

// Invoke runs fn on the UI loop.
func (h *Host) Invoke(fn func()) { h.App.Invoke(fn) }

// Spawn runs fn beside the UI loop.
func (h *Host) Spawn(fn func()) { h.work.Go(fn) }

// After runs fn on the loop once d went by, unless stop came first.
func (h *Host) After(d time.Duration, fn func()) (stop func()) {
	t := time.AfterFunc(d, func() { h.App.Invoke(fn) })
	return func() { t.Stop() }
}

// Changes is what a client of a service says it by that something of the
// service changed.
type Changes func(ctx context.Context) (changed <-chan struct{}, stop func() error, err error)

// Follow runs then on the loop whenever changes of what are told of, until
// stop.
func (h *Host) Follow(what string, changes Changes, then func()) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	changed, unwatch, err := changes(ctx)
	if err != nil {
		cancel()
		log.Printf("follow %s: %v", what, err)
		return func() {}
	}
	h.Spawn(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-changed:
				if !ok {
					return
				}
				h.Invoke(then)
			}
		}
	})
	return func() {
		cancel()
		if err := unwatch(); err != nil {
			log.Printf("follow %s: %v", what, err)
		}
	}
}

// Focus gives w the keyboard.
func (h *Host) Focus(w widget.Widget) error { return h.Win.SetFocus(w) }

// Focused has the keyboard, nil where nothing has.
func (h *Host) Focused() widget.Widget { return h.App.Focused() }

// SetTitle names the window.
func (h *Host) SetTitle(title string) { h.Win.SetTitle(title) }

// Toast tells of something done, with a button to undo it unless undo is nil.
func (h *Host) Toast(text string, undo func()) { h.Offer(text, h.Labels.Undo, undo) }

// Activating has do open a window of another app, which token has come to the
// front, "" where the compositor gives none.
func (h *Host) Activating(do func(token string)) {
	h.App.RequestActivationToken(func(token string, err error) {
		if err != nil {
			log.Printf("open another app without an activation token: %v", err)
		}
		do(token)
	})
}

// OpenSetting opens Settings at s.
func (h *Host) OpenSetting(s settingspage.Setting) {
	h.Activating(func(token string) {
		if err := settingspage.Start(s.Argv(), token); err != nil {
			log.Print(err)
			h.Toast(h.Labels.NoSettings, nil)
		}
	})
}

// Offer tells text, with a button of label that does something about it
// unless do is nil.
func (h *Host) Offer(text, label string, do func()) {
	if h.Win == nil {
		if err := h.Open(); err != nil {
			log.Printf("%v; %s", err, text)
			return
		}
	}
	h.offerOn(h.Win, text, label, do)
}

// ToastHere is Toast on whichever window of the application has the keyboard.
func (h *Host) ToastHere(text string, undo func()) { h.offerOn(nil, text, h.Labels.Undo, undo) }

func (h *Host) offerOn(win app.Host, text, label string, do func()) {
	toast, err := h.App.ShowToast(text, app.ToastLife, &app.ToastConfig{Host: win, CloseOnPress: true})
	if err != nil {
		log.Printf("toast %q: %v", text, err)
		return
	}
	if do != nil {
		toast.SetAction(label, do)
	}
}

func (h *Host) dialog(cfg app.DialogConfig) {
	cfg.Modal = true
	if _, err := h.App.NewDialog(h.Win, cfg); err != nil {
		log.Printf("dialog %q: %v", cfg.Title, err)
	}
}

func (h *Host) cancel() app.DialogButton {
	return app.DialogButton{Label: h.Labels.Cancel, Response: app.ResponseCancel, Role: app.ButtonRoleCancel}
}

// Confirm asks q.
func (h *Host) Confirm(q Confirmation) {
	h.dialog(app.DialogConfig{
		Title: q.Title, Description: q.Body, DefaultResponse: app.ResponseCancel, CancelResponse: app.ResponseCancel,
		Buttons: []app.DialogButton{h.cancel(), {Label: q.Verb, Response: answerYes, Appearance: app.AppearanceDestructive}},
		OnResponse: func(response string) {
			if response == answerYes {
				q.Yes()
			}
		},
	})
}

// Choose asks for one of options.
func (h *Host) Choose(title string, options []string, chose func(i int)) {
	buttons := make([]app.DialogButton, 0, len(options)+1)
	buttons = append(buttons, h.cancel())
	for i, o := range options {
		buttons = append(buttons, app.DialogButton{Label: o, Response: strconv.Itoa(i)})
	}
	h.dialog(app.DialogConfig{
		Title: title, CancelResponse: app.ResponseCancel, Buttons: buttons,
		OnResponse: func(response string) {
			if i, err := strconv.Atoi(response); err == nil && i >= 0 && i < len(options) {
				chose(i)
			}
		},
	})
}

// Shortcuts lists the window's keys.
func (h *Host) Shortcuts(title string, sections []widget.ShortcutSection) {
	h.dialog(app.DialogConfig{
		Title: title, Width: shortcutsWidth, Height: shortcutsHeight, Content: widget.NewShortcutsView(h.Font, sections),
		CancelResponse: app.ResponseCancel,
		Buttons:        []app.DialogButton{{Label: h.Labels.Close, Response: app.ResponseCancel, Role: app.ButtonRoleCancel}},
	})
}

// OpenURI opens uri in the application for it.
func (h *Host) OpenURI(uri string) {
	h.App.OpenURL(uri, func(err error) {
		if err != nil {
			log.Printf("open %s: %v", uri, err)
		}
	})
}

// ChooseFiles asks for files to read.
func (h *Host) ChooseFiles(title string, chose func(paths []string)) {
	if err := h.App.OpenFilesDialog(h.Win, app.FileDialogConfig{Title: title, OnOpen: chose}); err != nil {
		log.Printf("choose files: %v", err)
	}
}

// ChooseFolder asks for a folder.
func (h *Host) ChooseFolder(title string, chose func(path string)) {
	if err := h.App.OpenFolderDialog(h.Win, app.FileDialogConfig{Title: title, OnOpen: func(paths []string) { chose(paths[0]) }}); err != nil {
		log.Printf("choose a folder: %v", err)
	}
}

// SaveFile asks where to write a file, beginning with name.
func (h *Host) SaveFile(title, name string, chose func(path string)) {
	if err := h.App.SaveFileDialog(h.Win, app.SaveDialogConfig{Title: title, StartName: name, OnSave: chose}); err != nil {
		log.Printf("choose where to save %s: %v", name, err)
	}
}

// Print prints job; done is told how that went.
func (h *Host) Print(job app.PrintJob, done func(error)) { h.App.Print(h.Win, job, done) }

// CloseWindow closes the window.
func (h *Host) CloseWindow() { h.Win.Close() }

// Copy puts content on the clipboard.
func (h *Host) Copy(content transfer.Content) error { return h.App.Clipboard().Write(content) }

// Popover opens one of the window.
func (h *Host) Popover(cfg app.PopoverConfig) (dismiss func(), err error) {
	if h.Win == nil {
		return nil, errors.New("popover: the window is not open")
	}
	pop, err := h.App.OpenPopover(h.Win, cfg)
	if err != nil {
		return nil, fmt.Errorf("popover: %w", err)
	}
	return pop.Dismiss, nil
}
