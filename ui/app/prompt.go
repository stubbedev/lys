package app

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// PromptConfig is a one-entry question: the dialog's title, the
// message over the entry, the entry's initial text, and OnText, which
// gets the confirmed text.
type PromptConfig struct {
	Title, Message, Initial string
	OnText                  func(text string)
}

// PromptDialog opens a one-entry question dialog - the rename-prompt
// shape: the message, a single text entry prefilled with the initial
// text, Enter confirms with the entry's text (OnText, exactly once, on
// the loop), Escape cancels. Empty text refuses to close the dialog:
// prompts answer with something.
func (a *Application) PromptDialog(parent *Window, cfg PromptConfig) (*Dialog, error) {
	face := a.resolveFace(nil)
	if face == nil {
		return nil, ErrNoDialogFace
	}
	return a.NewDialog(parent, promptDialogConfig(face, cfg))
}

func promptDialogConfig(face render.Font, cfg PromptConfig) DialogConfig {
	th := widget.Current()
	entry := widget.NewEntry(widget.TextFace{Font: face, Px: 14}, th.Text)
	entry.SetText(cfg.Initial)
	body := widget.NewBox(widget.Column, 10, 4)
	if cfg.Message != "" {
		body.Append(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, cfg.Message, th.Text), false)
	}
	body.Append(entry, true)
	return DialogConfig{
		Title:   cfg.Title,
		Width:   360,
		Height:  150,
		Content: body,
		Modal:   true,
		Buttons: []DialogButton{
			{Label: widget.Tr("Cancel"), Response: ResponseCancel, Role: ButtonRoleCancel},
			{Label: widget.Tr("OK"), Response: ResponseOK, Role: ButtonRoleDefault},
		},
		DefaultResponse:  ResponseOK,
		CancelResponse:   ResponseCancel,
		ValidateResponse: func(resp string) bool { return resp != ResponseOK || entry.Text() != "" },
		OnResponse: func(resp string) {
			if resp == ResponseOK && cfg.OnText != nil {
				cfg.OnText(entry.Text())
			}
		},
	}
}

// Progress reports a ProgressDialog's progress to its caller.
type Progress struct {
	bar *widget.ProgressBar
}

// SetFraction moves the bar to f (clamped to [0, 1]).
func (p *Progress) SetFraction(f float64) { p.bar.SetValue(f) }

// ProgressDialog opens a modal progress dialog: a text line over a
// determinate bar the caller drives through the returned Progress.
// With an onCancel, a Cancel button and Escape respond "cancel" through
// it and leave closing to the caller: long work keeps the dialog up by
// holding the returned Dialog open until it Responds. Without one the
// dialog offers no cancel.
func (a *Application) ProgressDialog(parent *Window, title, text string, onCancel func()) (*Dialog, *Progress, error) {
	face := a.resolveFace(nil)
	if face == nil {
		return nil, nil, ErrNoDialogFace
	}
	p := &Progress{bar: widget.NewProgressBar(0)}
	d, err := a.NewDialog(parent, workDialogConfig(face, title, text, p.bar, onCancel))
	if err != nil {
		return nil, nil, err
	}
	return d, p, nil
}

// BusyDialog is ProgressDialog for work that cannot tell how far it
// is: a busy spinner in place of the bar.
func (a *Application) BusyDialog(parent *Window, title, text string, onCancel func()) (*Dialog, error) {
	face := a.resolveFace(nil)
	if face == nil {
		return nil, ErrNoDialogFace
	}
	spinner := widget.NewSpinner(28)
	spinner.SetSpinning(true)
	return a.NewDialog(parent, workDialogConfig(face, title, text, spinner, onCancel))
}

// workDialogConfig is the dialog of ProgressDialog and BusyDialog: text
// over the indicator, and a cancel that reaches onCancel, when given.
func workDialogConfig(face render.Font, title, text string, indicator widget.Widget, onCancel func()) DialogConfig {
	body := widget.NewBox(widget.Column, 12, 4)
	if text != "" {
		body.Append(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, text, widget.Current().Text), false)
	}
	body.Append(indicator, false)
	cfg := DialogConfig{
		Title:   title,
		Width:   360,
		Height:  140,
		Content: body,
		Modal:   true,
		Buttons: []DialogButton{},
	}
	if onCancel == nil {
		return cfg
	}
	cfg.Buttons = append(cfg.Buttons, DialogButton{Label: widget.Tr("Cancel"), Response: ResponseCancel, Role: ButtonRoleCancel})
	cfg.CancelResponse = "cancel"
	cfg.OnResponse = func(resp string) {
		if resp == ResponseCancel {
			onCancel()
		}
	}
	return cfg
}
