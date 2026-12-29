package settings

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// responseConfirm is the response of a dialog's affirmative action.
const responseConfirm = "confirm"

// responseBack is the response of going back to the step before.
const responseBack = "back"

// errNoWindow is a dialog asked for with no window to open it over.
var errNoWindow = errors.New("no window to ask in")

// actionKind is how a dialog's action between Cancel and the
// affirmative action looks.
type actionKind uint8

const (
	// actionDestructive loses data: the destructive fill.
	actionDestructive actionKind = iota
	// actionPlain is any other action: outlined.
	actionPlain
)

// dialogAction is a button of a dialog after its Cancel.
type dialogAction struct {
	label    string
	icon     string
	response string
	kind     actionKind
}

// dialogSpec is a modal dialog of the app: the title over the muted
// description, the content, and the buttons: Cancel, which Esc answers,
// always first, then the actions in order, then the affirmative action
// apply names on the primary fill, which Enter answers. So a destructive
// button never comes before Cancel.
type dialogSpec struct {
	title, description string
	// width is the dialog's width, lys-ui's message box's when zero.
	width          uint32
	content, focus widget.Widget
	actions        []dialogAction
	// apply labels the affirmative action, responseConfirm; empty for a
	// dialog without one, which Enter leaves alone. applyIcon goes before it.
	apply, applyIcon string
	// back goes to the step before this one, on a button in the place of
	// Cancel. Esc still answers Cancel.
	back func()
	// submit, when set, takes the affirmative action in place of closing
	// the dialog: it gets closeDialog, which it calls once the dialog may
	// close, and the dialog stays open until then.
	submit     func(closeDialog func())
	onResponse func(response string)
	onClosed   func()
}

// config is lys-ui's message box for s, closeDialog closing it for
// submit: Enter answers the affirmative action alone, so a dialog
// without one leaves Enter alone rather than answer Cancel.
func (s dialogSpec) config(closeDialog func()) app.DialogConfig {
	buttons := make([]app.DialogButton, 0, len(s.actions)+2)
	t := locale.T()
	if s.back != nil {
		buttons = append(buttons, app.DialogButton{Label: t.Get("settings-back"), Icon: symbolic.ArrowLeft, Response: responseBack, Appearance: app.AppearancePlain})
	} else {
		buttons = append(buttons, app.DialogButton{Label: t.Get("settings-cancel"), Response: app.ResponseCancel, Role: app.ButtonRoleCancel, Appearance: app.AppearancePlain})
	}
	for _, a := range s.actions {
		look := app.AppearancePlain
		if a.kind == actionDestructive {
			look = app.AppearanceDestructive
		}
		buttons = append(buttons, app.DialogButton{Label: a.label, Icon: a.icon, Response: a.response, Appearance: look})
	}
	if s.apply != "" {
		buttons = append(buttons, app.DialogButton{Label: s.apply, Icon: s.applyIcon, Response: responseConfirm, Role: app.ButtonRoleDefault, Appearance: app.AppearanceSuggested})
	}
	cfg := app.MessageBoxConfig(s.title, s.description, buttons, func(r string) {
		switch {
		case r == responseBack:
			s.back()
		case s.onResponse != nil:
			s.onResponse(r)
		}
	})
	cfg.CancelResponse = app.ResponseCancel
	if s.apply == "" {
		cfg.DefaultResponse = ""
	}
	if s.width != 0 {
		cfg.Width = s.width
	}
	cfg.Content, cfg.Focus, cfg.OnClosed = s.content, s.focus, s.onClosed
	if s.submit != nil {
		cfg.ValidateResponse = func(r string) bool {
			if r != responseConfirm {
				return true
			}
			s.submit(closeDialog)
			return false
		}
	}
	return cfg
}

// openDialog opens s over the window, returning what closes it without
// a response; what says what the dialog is for in the error when there
// is no window.
func (k *kit) openDialog(what string, s dialogSpec) (closeDialog func(), err error) {
	if k.pickers == nil {
		return nil, fmt.Errorf("settings: %s: %w", what, errNoWindow)
	}
	closeDialog = k.pickers.dialog(s.config(func() { closeDialog() }))
	return closeDialog, nil
}

// confirmSpec is the question messages under key name: key-title over
// key-description, Cancel and the destructive key-confirm, which alone
// runs onConfirm. args fill the title and description.
func confirmSpec(key string, onConfirm func(), args ...i18n.Arg) dialogSpec {
	t := locale.T()
	return dialogSpec{
		title:       t.Get(key+"-title", args...),
		description: t.Get(key+"-description", args...),
		actions:     []dialogAction{{label: t.Get(key + "-confirm"), response: responseConfirm, kind: actionDestructive}},
		onResponse: func(r string) {
			if r == responseConfirm {
				onConfirm()
			}
		},
	}
}

// confirm asks the question under key before onConfirm (confirmSpec);
// what names the action in the error when there is no window.
func (k *kit) confirm(what, key string, onConfirm func(), args ...i18n.Arg) error {
	_, err := k.openDialog(what, confirmSpec(key, onConfirm, args...))
	return err
}

// resetAllDialog is the reset-all question (ConfirmResetAll), dropping
// the overrides on confirm.
func resetAllDialog(k *kit) app.DialogConfig {
	return confirmSpec("settings-reset-all", k.resetAll).config(func() {})
}
