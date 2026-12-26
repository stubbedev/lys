package app

import (
	"errors"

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
// closed by a response, Esc, a click on the scrim or a drag down.
// cfg.Presentation picks one, decided when the dialog opens.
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
	hw.setRoot(d.sheet)
	d.sheet.SetOpen(true)
	return nil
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
	if d.host.router.Root == widget.Widget(d.sheet) {
		d.host.setRoot(d.sheet.Content())
	}
	if d.cfg.OnClosed != nil {
		d.cfg.OnClosed()
	}
}
