package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestTheFocusedTextFieldIsEditable(t *testing.T) {
	face, white := entryFace(t), render.RGB(255, 255, 255)
	search := NewSearchEntry(TextFace{Font: face, Px: 12}, "find")
	combo := NewComboEntry(TextFace{Font: face, Px: 12}, []string{"a", "b"}, "a")
	spin := NewSpinButton(TextFace{Font: face, Px: 12}, white, 0, 10, 1, 0)
	label := NewEditableLabel(TextFace{Font: face, Px: 12}, white, "name")
	for _, tc := range []struct {
		name  string
		field Widget
	}{
		{"entry", NewEntry(TextFace{Font: face, Px: 12}, white)},
		{"text area", NewTextArea(TextFace{Font: face, Px: 12}, white)},
		{"search entry", search},
		{"search entry's entry", search.Entry},
		{"combo entry", combo},
		{"combo entry's entry", combo.Entry},
		{"spin button", spin},
		{"spin button's entry", spin.Entry},
		{"editable label", label},
		{"editable label's entry", label.Entry},
		{"one-time code input", NewInputOTP(face, OTPDigits, 3, 3)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := NewBox(Column, 0, 0)
			root.Append(tc.field, false)
			r := &Router{Root: root}
			if err := r.SetFocus(tc.field); err != nil {
				t.Fatal(err)
			}
			if !Editable(r.Focused()) {
				t.Errorf("focused %T is not editable", r.Focused())
			}
		})
	}
}

func TestWhatTakesNoTextIsNotEditable(t *testing.T) {
	button := NewButton(NewSpacer(1, 1), 0, 0)
	root := NewBox(Column, 0, 0)
	root.Append(button, false)
	r := &Router{Root: root}
	if Editable(r.Focused()) {
		t.Error("nothing focused is editable")
	}
	if err := r.SetFocus(button); err != nil {
		t.Fatal(err)
	}
	if Editable(r.Focused()) {
		t.Error("a focused button is editable")
	}
	toggle := NewSwitch(false)
	root.Append(toggle, false)
	if err := r.SetFocus(toggle); err != nil {
		t.Fatal(err)
	}
	if Editable(r.Focused()) {
		t.Error("a focused switch, which takes Space, is editable")
	}
	if Editable(NewLabel(TextFace{Font: entryFace(t), Px: 12}, "text", render.RGB(0, 0, 0))) {
		t.Error("a label is editable")
	}
}
