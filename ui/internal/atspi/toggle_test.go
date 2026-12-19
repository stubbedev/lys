package atspi

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ui/widget"
)

// A toggle button serves AT-SPI's toggle-button role and the pressed
// state while active, as GTK's does; an inactive one is not pressed.
func TestToggleButtonRoleAndPressedState(t *testing.T) {
	if got := atspiRole(widget.RoleToggleButton); got != roleToggleButton || roleToggleButton != 62 {
		t.Errorf("role = %d, want ATSPI_ROLE_TOGGLE_BUTTON (62)", got)
	}
	b := &Bridge{}
	tr := &tree{nodes: map[int32]*anode{
		1: {id: 1, st: widget.A11yState{Role: widget.RoleToggleButton, Enabled: true, Pressed: true}},
		2: {id: 2, st: widget.A11yState{Role: widget.RoleToggleButton, Enabled: true}},
	}}
	if !slices.Contains(b.statesOf(tr, 1), statePressed) || statePressed != 20 {
		t.Error("an active toggle does not serve ATSPI_STATE_PRESSED (20)")
	}
	if slices.Contains(b.statesOf(tr, 2), statePressed) {
		t.Error("an inactive toggle serves pressed")
	}
}

// Every semantic role serves its own AT-SPI role and name: a role the
// table lacks would read as an unlabeled filler, as toggle buttons and
// level bars once did.
func TestEverySemanticRoleMapsToAtspi(t *testing.T) {
	for r := widget.RoleNone + 1; r.String() != "none"; r++ {
		if got := atspiRoleOf(r); got.id == roleFiller || got.name == "filler" {
			t.Errorf("%v serves %+v, want its own role", r, got)
		}
	}
	if got := atspiRoleName(widget.RoleToggleButton); got != "toggle button" {
		t.Errorf("toggle button role name = %q", got)
	}
}

// A radio button serves AT-SPI's radio-button role, the checked state
// while checked and never pressed.
func TestRadioButtonRoleAndCheckedState(t *testing.T) {
	if got := atspiRole(widget.RoleRadio); got != roleRadioButton || roleRadioButton != 44 {
		t.Errorf("role = %d, want ATSPI_ROLE_RADIO_BUTTON (44)", got)
	}
	if got := atspiRoleName(widget.RoleRadio); got != "radio button" {
		t.Errorf("radio role name = %q", got)
	}
	b := &Bridge{}
	tr := &tree{nodes: map[int32]*anode{
		1: {id: 1, st: widget.A11yState{Role: widget.RoleRadio, Enabled: true, Checked: true}},
		2: {id: 2, st: widget.A11yState{Role: widget.RoleRadio, Enabled: true}},
	}}
	if s := b.statesOf(tr, 1); !slices.Contains(s, stateChecked) || slices.Contains(s, statePressed) {
		t.Errorf("a checked radio serves %v, want ATSPI_STATE_CHECKED and not pressed", s)
	}
	if slices.Contains(b.statesOf(tr, 2), stateChecked) {
		t.Error("an unchecked radio serves checked")
	}
}

func TestImageServesTheAtspiImageRole(t *testing.T) {
	if got := atspiRoleOf(widget.RoleImage); got.id != roleImage || roleImage != 27 || got.name != "image" {
		t.Errorf("image serves %+v, want ATSPI_ROLE_IMAGE (27) \"image\"", got)
	}
}

// A masked entry serves AT-SPI's password-text role with the text
// interface and the single-line state, as GTK's password entry does.
func TestPasswordTextRoleServesTextAndSingleLine(t *testing.T) {
	if got := atspiRoleOf(widget.RolePasswordText); got != (atspiRoleInfo{40, "password text"}) {
		t.Errorf("role = %+v, want ATSPI_ROLE_PASSWORD_TEXT (40) named password text", got)
	}
	if got := ifacesForRole(widget.RolePasswordText); got != ifText {
		t.Errorf("password text serves %b, want the text interface", got)
	}
	tr := &tree{nodes: map[int32]*anode{
		1: {id: 1, st: widget.A11yState{Role: widget.RolePasswordText, Enabled: true}},
	}}
	if !slices.Contains((&Bridge{}).statesOf(tr, 1), stateSingleLine) {
		t.Error("a password field does not serve the single-line state")
	}
}
