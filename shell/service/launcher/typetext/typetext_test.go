package typetext

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/keytest"
)

func TestAKeymapBindsEachCharacterOnce(t *testing.T) {
	keymap, codes, err := Keymap("🧑‍🚀🧑", 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint32{1, 2, 3, 1}; !slices.Equal(codes, want) {
		t.Errorf("codes %v, want %v", codes, want)
	}
	for _, sym := range []string{"U1F9D1", "U200D", "U1F680"} {
		if strings.Count(string(keymap), sym) != 1 {
			t.Errorf("%s not bound exactly once:\n%s", sym, keymap)
		}
	}
	if strings.Contains(string(keymap), "include") {
		t.Errorf("a keymap including files a client may not have:\n%s", keymap)
	}
}

// A newline and a tab are bound to the keys that enter them, and the
// caret's steps back to one Left key pressed after the text.
func TestAKeymapEntersLinesAndLeavesTheCaret(t *testing.T) {
	keymap, codes, err := Keymap("a\n\ta", 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint32{1, 2, 3, 1, 4, 4}; !slices.Equal(codes, want) {
		t.Errorf("codes %v, want %v", codes, want)
	}
	for _, sym := range []string{"[ Return ]", "[ Tab ]", "[ Left ]"} {
		if strings.Count(string(keymap), sym) != 1 {
			t.Errorf("%s not bound exactly once:\n%s", sym, keymap)
		}
	}
	if plain, codes, err := Keymap("ab", 0); err != nil || strings.Contains(string(plain), "Left") || len(codes) != 2 {
		t.Errorf("no caret step: codes %v, %v", codes, err)
	}
	if _, _, err := Keymap("ab", -1); err == nil {
		t.Error("a caret stepping forward must be an error")
	}
}

func TestAKeymapRefusesWhatItCannotHold(t *testing.T) {
	if _, _, err := Keymap("", 0); err == nil {
		t.Error("no text must be an error")
	}
	var b strings.Builder
	for r := rune(0x4e00); r < 0x4e00+maxKeys+1; r++ {
		b.WriteRune(r)
	}
	if _, _, err := Keymap(b.String(), 0); err == nil || !strings.Contains(err.Error(), "do not fit") {
		t.Errorf("too many characters: %v", err)
	}
}

func TestThePasteKeymapHoldsShiftAndInsertAlone(t *testing.T) {
	keymap := string(PasteKeymap())
	for _, want := range []string{
		"<K42> = 50;", "<K110> = 118;",
		"key <K42> { type = \"ONE_LEVEL\", [ Shift_L ] };",
		"key <K110> { type = \"ONE_LEVEL\", [ Insert ] };",
		"modifier_map Shift { <K42> };",
	} {
		if !strings.Contains(keymap, want) {
			t.Errorf("the paste keymap lacks %q:\n%s", want, keymap)
		}
	}
	if n := strings.Count(keymap, "key <"); n != 2 {
		t.Errorf("%d keys, want the chord's two:\n%s", n, keymap)
	}
	if strings.Contains(keymap, "include") {
		t.Errorf("a keymap including files a client may not have:\n%s", keymap)
	}
	if text, _, err := Keymap("ab", 0); err != nil || strings.Contains(string(text), "modifier_map") {
		t.Errorf("a text keymap binds a modifier:\n%s", text)
	}
}

// focusedEntry is an entry in a window of a that holds the keyboard,
// with a's clipboard to paste from.
func focusedEntry(t *testing.T, a *app.Application) *widget.Entry {
	t.Helper()
	font, err := app.Font("sans", 14)
	if err != nil {
		t.Fatal(err)
	}
	entry := widget.NewEntry(widget.TextFace{Font: font, Px: 14}, 0)
	if err := apptest.On(a, func() error {
		a.SetClipboard(app.NewClipboard(a.Session()))
		win, err := a.NewWindow(app.WindowConfig{Title: "typetext", Width: 300, Height: 80, Root: entry})
		if err != nil {
			return err
		}
		return win.SetFocus(entry)
	}); err != nil {
		t.Fatal(err)
	}
	return entry
}

// On a real compositor, Paste pastes the clipboard into the focused
// entry, types nothing of its own, and leaves the keyboard's own keys
// meaning what they did.
func TestPastePastesTheClipboardInTheFocusedWindow(t *testing.T) {
	a := apptest.Run(t)
	entry := focusedEntry(t, a)
	kb := keytest.Dial(t, a)
	keytest.AwaitFocus(t, a)
	const want = "pasted 📋 text"
	if err := apptest.On(a, func() error {
		dc, err := a.DataControl()
		if err != nil {
			return err
		}
		_, err = dc.SetSelection(app.SelectionClipboard, app.SelectionSource{
			Mimes: []string{"text/plain;charset=utf-8"},
			Data:  func(string) []byte { return []byte(want) },
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := Paste(); err != nil {
		t.Fatal(err)
	}
	apptest.Until(t, a, "the entry to hold the clipboard", func() bool { return entry.Text() == want })
	kb.Tap(keytest.H)
	apptest.Until(t, a, "the seat's own key after it", func() bool { return entry.Text() == want+"h" })
}

// With nothing on the clipboard, Paste enters nothing: Insert is not
// text, and Shift is no key a window could type.
func TestPasteOnAnEmptyClipboardEntersNothing(t *testing.T) {
	a := apptest.Run(t)
	entry := focusedEntry(t, a)
	kb := keytest.Dial(t, a)
	keytest.AwaitFocus(t, a)
	if err := Paste(); err != nil {
		t.Fatal(err)
	}
	kb.Tap(keytest.H)
	apptest.Until(t, a, "the seat's own key", func() bool { return entry.Text() != "" })
	if got := apptest.On(a, entry.Text); got != "h" {
		t.Errorf("entry holds %q, want the h typed after the paste alone", got)
	}
}

// On a real compositor, what Type enters reaches the focused entry, and
// the keyboard's own keys still mean what they did afterwards.
func TestTypeEntersTextInTheFocusedWindow(t *testing.T) {
	a := apptest.Run(t)
	entry := focusedEntry(t, a)
	kb := keytest.Dial(t, a)
	keytest.AwaitFocus(t, a)
	const want = "😆🧑‍🚀é"
	if err := Type(want, 0); err != nil {
		t.Fatal(err)
	}
	apptest.Until(t, a, "the entry to hold the text", func() bool { return entry.Text() == want })
	kb.Tap(keytest.H)
	apptest.Until(t, a, "the seat's own key after it", func() bool { return entry.Text() == want+"h" })
}

// The caret is left where Type steps it back to: the next key lands
// there, not at the text's end.
func TestTypeLeavesTheCaretBeforeTheTextsEnd(t *testing.T) {
	a := apptest.Run(t)
	entry := focusedEntry(t, a)
	kb := keytest.Dial(t, a)
	keytest.AwaitFocus(t, a)
	if err := Type("abcd", 2); err != nil {
		t.Fatal(err)
	}
	apptest.Until(t, a, "the entry to hold the text", func() bool { return entry.Text() == "abcd" })
	kb.Tap(keytest.H)
	apptest.Until(t, a, "the key two characters before the end", func() bool { return entry.Text() == "abhcd" })
}
