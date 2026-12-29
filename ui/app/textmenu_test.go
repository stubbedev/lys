package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

type fakeTextSource struct {
	held     string
	mimes    []string
	written  []string
	writeErr error
	readErr  error
}

func (f *fakeTextSource) WriteText(s string) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.written = append(f.written, s)
	f.held, f.mimes = s, []string{mediatype.UTF8Text}
	return nil
}

func (f *fakeTextSource) Write(c transfer.Content) error {
	data, err := c.Bytes(mediatype.HTML)
	if err != nil {
		return err
	}
	return f.WriteText(string(data))
}

func (f *fakeTextSource) ReadText(done func(string, error)) { done(f.held, f.readErr) }

func (f *fakeTextSource) Read(_ []string, done func([]byte, string, error)) {
	done(nil, "", f.readErr)
}

func (f *fakeTextSource) Offers(mime string) bool { return slices.Contains(f.mimes, mime) }

func TestEditClipboardCopiesAndPastesText(t *testing.T) {
	refused := errors.New("claim refused")
	t.Run("copy lands", func(t *testing.T) {
		var reported []error
		src := &fakeTextSource{}
		k := &editClipboard{clip: src, report: func(err error) { reported = append(reported, err) }}
		if !k.CopyText("hi") || !slices.Equal(src.written, []string{"hi"}) || len(reported) != 0 {
			t.Errorf("copy wrote %q and reported %v", src.written, reported)
		}
	})
	t.Run("a copy of more than text lands", func(t *testing.T) {
		src := &fakeTextSource{}
		k := &editClipboard{clip: src, report: func(err error) { t.Errorf("reported %v", err) }}
		if !k.CopyContent(transfer.HTML("<b>hi</b>", "hi")) || !slices.Equal(src.written, []string{"<b>hi</b>"}) {
			t.Errorf("copy wrote %q", src.written)
		}
		src.writeErr = refused
		var reported []error
		k.report = func(err error) { reported = append(reported, err) }
		if k.CopyContent(transfer.HTML("<b>hi</b>", "hi")) || len(reported) != 1 || !errors.Is(reported[0], refused) {
			t.Errorf("a refused copy reported %v", reported)
		}
	})
	t.Run("a refused copy reports and says so", func(t *testing.T) {
		var reported []error
		k := &editClipboard{clip: &fakeTextSource{writeErr: refused}, report: func(err error) { reported = append(reported, err) }}
		if k.CopyText("hi") || len(reported) != 1 || !errors.Is(reported[0], refused) {
			t.Errorf("a refused copy reported %v", reported)
		}
	})
	t.Run("paste hands the text over", func(t *testing.T) {
		k := &editClipboard{clip: &fakeTextSource{held: "hi"}, report: func(err error) { t.Errorf("reported %v", err) }}
		var got []string
		k.PasteText(func(s string) { got = append(got, s) })
		if !slices.Equal(got, []string{"hi"}) {
			t.Errorf("pasted %q", got)
		}
	})
	t.Run("a failed paste reports and pastes nothing", func(t *testing.T) {
		var reported []error
		k := &editClipboard{clip: &fakeTextSource{held: "hi", readErr: refused}, report: func(err error) { reported = append(reported, err) }}
		k.PasteText(func(s string) { t.Errorf("pasted %q", s) })
		if len(reported) != 1 || !errors.Is(reported[0], refused) {
			t.Errorf("a failed paste reported %v", reported)
		}
	})
	for _, tc := range []struct {
		name  string
		mimes []string
		want  bool
	}{
		{"plain text", []string{mediatype.UTF8Text}, true},
		{"an image alone", transfer.ImageMimes(), false},
		{"nothing", nil, false},
	} {
		t.Run("holds text: "+tc.name, func(t *testing.T) {
			k := &editClipboard{clip: &fakeTextSource{mimes: tc.mimes}, report: func(error) {}}
			if got := k.Holds(transfer.TextMimes()); got != tc.want {
				t.Errorf("Holds = %v, want %v", got, tc.want)
			}
		})
	}
}

type menuRecordingHost struct {
	surfaceHost
	menus [][]widget.MenuItem
}

func (h *menuRecordingHost) OpenMenu(_ widget.Boundser, _ widget.TextFace, items []widget.MenuItem, _ widget.MenuOptions) {
	h.menus = append(h.menus, items)
}

// An application offers Copy and Cut in an entry's text menu while
// text is selected, with no clipboard set up by the app, and neither
// while none is; with nothing on the clipboard Paste stays disabled.
func TestAnApplicationsTextMenuCopiesWithoutSetup(t *testing.T) {
	a := NewTestApplication(t, wlsession.Unconnected())
	host := &menuRecordingHost{a: a}
	e := widget.NewEntry(widget.TextFace{Font: testFace(t), Px: 14}, 0)
	widget.SetSurfaceHost(e, host)
	e.SetText("hello")
	open := func() map[string]widget.MenuItem {
		t.Helper()
		e.OpenContextMenu(widget.Point{X: 2, Y: 2})
		rows := map[string]widget.MenuItem{}
		for _, it := range host.menus[len(host.menus)-1] {
			rows[it.Label] = it
		}
		return rows
	}
	if rows := open(); rows["Copy"].Enabled() || rows["Cut"].Enabled() {
		t.Errorf("with nothing selected: copy %v, cut %v", rows["Copy"].Enabled(), rows["Cut"].Enabled())
	}
	e.SelectAll()
	if rows := open(); !rows["Copy"].Enabled() || !rows["Cut"].Enabled() || rows["Paste"].Enabled() {
		t.Errorf("with text selected: copy %v, cut %v, paste %v", rows["Copy"].Enabled(), rows["Cut"].Enabled(), rows["Paste"].Enabled())
	}
}

func TestTextMenuReachesTheApplicationClipboard(t *testing.T) {
	a := accelApp()
	host := &menuRecordingHost{a: a}
	e := widget.NewEntry(widget.TextFace{Font: testFace(t), Px: 14}, 0)
	widget.SetSurfaceHost(e, host)
	e.SetText("hello")
	e.SelectAll()
	open := func() map[string]widget.MenuItem {
		t.Helper()
		e.OpenContextMenu(widget.Point{X: 2, Y: 2})
		rows := map[string]widget.MenuItem{}
		for _, it := range host.menus[len(host.menus)-1] {
			rows[it.Label] = it
		}
		return rows
	}

	rows := open()
	for _, label := range []string{"Cut", "Copy", "Paste"} {
		if rows[label].Enabled() {
			t.Errorf("%s is enabled without a clipboard", label)
		}
	}

	src := &fakeTextSource{}
	a.editClip = &editClipboard{clip: src, report: a.reportTransfer}
	rows = open()
	if !rows["Copy"].Enabled() || !rows["Cut"].Enabled() || rows["Paste"].Enabled() {
		t.Fatalf("with an empty clipboard: copy %v, cut %v, paste %v", rows["Copy"].Enabled(), rows["Cut"].Enabled(), rows["Paste"].Enabled())
	}
	rows["Copy"].Run()()
	if !slices.Equal(src.written, []string{"hello"}) {
		t.Fatalf("Copy wrote %q", src.written)
	}
	e.MoveEnd()
	rows = open()
	if !rows["Paste"].Enabled() {
		t.Fatal("Paste is disabled with text on the clipboard")
	}
	rows["Paste"].Run()()
	if e.Text() != "hellohello" {
		t.Errorf("Paste left %q", e.Text())
	}
}

func TestEditKeysCopyAndCutNothingOutOfAPasswordEntry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		echo    widget.Echo
		written []string
		left    string
	}{
		{"plain", widget.EchoNormal, []string{"secret", "secret"}, ""},
		{"password", widget.EchoPassword, nil, "secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, e := newPrimaryEntry(t)
			e.SetEcho(tc.echo)
			e.SetText("secret")
			src := &fakeTextSource{}
			clip := &editClipboard{clip: src, report: func(err error) { t.Errorf("reported %v", err) }}
			for _, cmd := range []widget.EditCommand{widget.EditSelectAll, widget.EditCopy, widget.EditCut} {
				if !runEdit(r, clip, cmd, widget.ModCtrl) {
					t.Fatalf("edit %d left the press unspent", cmd)
				}
			}
			if !slices.Equal(src.written, tc.written) || e.Text() != tc.left {
				t.Errorf("copy and cut wrote %q and left %q, want %q and %q", src.written, e.Text(), tc.written, tc.left)
			}
		})
	}
}

func TestEditKeysStillSelectAndPasteIntoAPasswordEntry(t *testing.T) {
	r, e := newPrimaryEntry(t)
	e.SetEcho(widget.EchoPassword)
	e.SetText("old")
	clip := &editClipboard{clip: &fakeTextSource{held: "pass"}, report: func(err error) { t.Errorf("reported %v", err) }}
	for _, cmd := range []widget.EditCommand{widget.EditSelectAll, widget.EditPaste} {
		if !runEdit(r, clip, cmd, widget.ModCtrl) {
			t.Fatalf("edit %d left the press unspent", cmd)
		}
	}
	if e.Text() != "pass" {
		t.Errorf("select all and paste left %q", e.Text())
	}
}
