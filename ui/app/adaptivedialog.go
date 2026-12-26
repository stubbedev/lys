package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
)

// DialogPresentation is how an adaptive dialog shows.
type DialogPresentation uint8

const (
	// PresentAuto floats the dialog when the parent is wide enough and
	// shows it as a bottom sheet inside the parent otherwise.
	PresentAuto DialogPresentation = iota
	// PresentFloating always shows a parented dialog window.
	PresentFloating
	// PresentBottomSheet always shows a sheet inside the parent window.
	PresentBottomSheet
)

const defaultSheetBelow = 450

// AdaptiveDialogConfig declares an AdaptiveDialog: a DialogConfig plus
// how to present it.
type AdaptiveDialogConfig struct {
	DialogConfig
	// Presentation picks the presentation; PresentAuto by default.
	Presentation DialogPresentation
	// SheetBelow is the parent width (logical pixels) under which
	// PresentAuto uses the bottom sheet; zero means 450, libadwaita's
	// narrow breakpoint.
	SheetBelow int
}

// AdaptiveDialog opens a dialog over parent as libadwaita's adaptive
// AdwDialog does: over a wide parent a regular window-modal dialog, over
// a narrow one a bottom sheet sliding up inside the parent window,
// closed by a response, Esc, a click on the scrim or a drag down. The
// sheet has the parent's keys while it is open, cfg.Focus or nothing
// focused, and hands them back as it closes. cfg.Presentation picks one,
// decided when the dialog opens.
func (a *Application) AdaptiveDialog(parent *Window, cfg AdaptiveDialogConfig) error {
	if parent == nil {
		return errors.New("app: an adaptive dialog needs a parent window")
	}
	if cfg.presentOver(parent) == PresentFloating {
		_, err := a.NewDialog(parent, cfg.DialogConfig)
		return err
	}
	return a.openSheetDialog(parent, cfg.DialogConfig)
}

func (cfg AdaptiveDialogConfig) presentOver(parent *Window) DialogPresentation {
	if cfg.Presentation != PresentAuto {
		return cfg.Presentation
	}
	below := cfg.SheetBelow
	if below <= 0 {
		below = defaultSheetBelow
	}
	if w, _ := parent.Size(); w > 0 && w < below {
		return PresentBottomSheet
	}
	return PresentFloating
}

// sheetDialog is a dialog shown as a bottom sheet over its host's tree.
type sheetDialog struct {
	cfg       DialogConfig
	sheet     *widget.Sheet
	host      *hostWindow
	focus     widget.HeldFocus
	responded bool
	closed    bool
}

func (a *Application) openSheetDialog(parent *Window, cfg DialogConfig) error {
	hw := a.hostWindowOf(parent)
	if hw == nil {
		return errors.New("app: the dialog's parent window is not open")
	}
	d := &sheetDialog{cfg: cfg, host: hw}
	frame, err := a.dialogRoot(cfg, d.respond)
	if err != nil {
		return err
	}
	d.sheet = widget.NewBottomSheet(hw.router.Root, frame.root)
	d.sheet.OnClosed = d.sheetClosed
	d.focus = hw.router.HoldFocus()
	hw.setRoot(d.sheet)
	d.sheet.SetOpen(true)
	if err := hw.router.SetFocus(cfg.Focus); err != nil {
		hw.unwrap(d.sheet, d.sheet.Content())
		hw.router.ReturnFocus(d.focus)
		return fmt.Errorf("app: dialog focus: %w", err)
	}
	hw.sheets = append(hw.sheets, d)
	return nil
}

// topSheet is the dialog that has the window's keys: the one shown on the
// topmost sheet, nil without one.
func (w *hostWindow) topSheet() *sheetDialog {
	if len(w.sheets) == 0 {
		return nil
	}
	return w.sheets[len(w.sheets)-1]
}

// key closes the sheet on Escape and otherwise answers the key as the
// dialog's window does.
func (d *sheetDialog) key(sym xkb.Keysym) {
	if sym == xkb.KeyEscape {
		d.sheet.SetOpen(false)
		return
	}
	if response, ok := dialogResponseForKey(d.cfg, sym); ok {
		d.respond(response)
	}
}

// respond answers the dialog as Dialog.Respond does.
func (d *sheetDialog) respond(response string) {
	if d.responded || d.closed {
		return
	}
	if v := d.cfg.ValidateResponse; v != nil && !v(response) {
		return
	}
	d.responded = true
	if d.cfg.OnResponse != nil {
		d.cfg.OnResponse(response)
	}
	d.sheet.SetOpen(false)
}

func (d *sheetDialog) sheetClosed() {
	if d.closed {
		return
	}
	if !d.responded && d.cfg.CancelResponse != "" && d.cfg.OnResponse != nil {
		d.cfg.OnResponse(d.cfg.CancelResponse)
	}
	d.responded, d.closed = true, true
	d.drop()
	if d.cfg.OnClosed != nil {
		d.cfg.OnClosed()
	}
}

// drop takes the closed dialog off its window: out of the tree, its keys
// back to what is below it and the focus to where it was. A sheet that
// covers it, opened from its response, returns that focus in its stead.
func (d *sheetDialog) drop() {
	w := d.host
	w.unwrap(d.sheet, d.sheet.Content())
	i := slices.Index(w.sheets, d)
	if covering := i + 1; covering < len(w.sheets) {
		w.sheets[covering].focus = d.focus
	} else {
		w.router.ReturnFocus(d.focus)
	}
	w.sheets = slices.Delete(w.sheets, i, i+1)
}

// moveSheets shows old's sheets over hw, the window rebuilt from it.
func moveSheets(old, hw *hostWindow) {
	if len(old.sheets) == 0 {
		return
	}
	hw.sheets = old.sheets
	for _, d := range hw.sheets {
		d.host = hw
	}
	hw.setRoot(old.router.Root)
}
