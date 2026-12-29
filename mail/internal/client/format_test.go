package client

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// writeTo starts a new message to Grace holding text, the signature
// after it.
func writeTo(t *testing.T, hs *harness, text string) composeView {
	t.Helper()
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() {
		m.to.Input.SetText("grace@navy.example")
		m.text.SetText(text + m.text.Text())
	})
	return m
}

// sendNow sends m and is what went out.
func sendNow(t *testing.T, hs *harness, m composeView) mailapi.Draft {
	t.Helper()
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	sent := hs.mail.compose().sent
	if len(sent) != 1 {
		t.Fatalf("sent %d messages; toasts %q", len(sent), hs.toasts)
	}
	return sent[0].Draft
}

// tools is the toolbar's toggles, by what they say.
func (hs *harness) tools() map[string]*widget.ToggleButton {
	out := map[string]*widget.ToggleButton{}
	hs.run(func() {
		f := hs.c.composer.format
		buttons := []*widget.ToggleButton{f.link}
		for _, t := range f.marks {
			buttons = append(buttons, t.ToggleButton)
		}
		for _, t := range f.kinds {
			buttons = append(buttons, t.ToggleButton)
		}
		for _, b := range buttons {
			out[strings.SplitN(b.TooltipText(), " (", 2)[0]] = b
		}
	})
	return out
}

// visible reports w shown.
func (hs *harness) visible(w interface{ Visible() bool }) bool {
	var shown bool
	hs.run(func() { shown = w.Visible() })
	return shown
}

func TestTextWithoutFormattingGoesAsPlainTextOnly(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "They run.\n")
	if d := sendNow(t, hs, m); d.HTML != "" || d.Text != "They run.\n\n-- \nAda\nAnalyst\n" {
		t.Fatalf("sent the text %q and the HTML %q", d.Text, d.HTML)
	}
}

func TestBoldTextGoesAsHTMLBesideItsPlainTextAndTheToolbarShowsIt(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "They run.\n")
	bold := locale.T().Get("mail-format-bold")
	hs.do(func() { m.text.Select(5, 8) })
	if hs.tools()[bold].Active() {
		t.Fatal("bold shows on before anything is bold")
	}
	hs.composeKey(m, 'b', app.ModCtrl)
	if !hs.tools()[bold].Active() {
		t.Error("bold shows off on bold text")
	}
	d := sendNow(t, hs, m)
	if d.Text != "They run.\n\n-- \nAda\nAnalyst\n" || !strings.Contains(d.HTML, "They <b>run</b>.") {
		t.Fatalf("sent the text %q and the HTML %q", d.Text, d.HTML)
	}
}

func TestBoldWithNothingSelectedShowsForWhatIsTypedNext(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "x\n")
	bold := locale.T().Get("mail-format-bold")
	hs.do(func() { m.text.SetCaret(1) })
	hs.composeKey(m, 'b', app.ModCtrl)
	if !hs.tools()[bold].Active() {
		t.Fatal("bold shows off after Ctrl+B for what is typed next")
	}
	hs.composeKey(m, 'b', app.ModCtrl)
	if hs.tools()[bold].Active() {
		t.Fatal("bold shows on after Ctrl+B twice")
	}
}

func TestTheShortcutsToggleItalicAndUnderlineAndTheToolbarTheKinds(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "Steps\n")
	hs.do(func() { m.text.Select(0, 5) })
	hs.composeKey(m, 'i', app.ModCtrl)
	hs.composeKey(m, 'u', app.ModCtrl)
	hs.composeKey(m, 'u', app.ModCtrl)
	tools := hs.tools()
	t9n := locale.T()
	hs.do(func() { tools[t9n.Get("mail-format-numbered")].OnClick() })
	hs.run(func() {
		if got := m.text.Marks(); got != richtext.Italic {
			t.Errorf("marks %v after Ctrl+I, Ctrl+U, Ctrl+U, want italic", got)
		}
		if kind, _ := m.text.Kind(); kind != richtext.Numbered {
			t.Errorf("the line is %v after the numbered list's button", kind)
		}
	})
	if !tools[t9n.Get("mail-format-numbered")].Active() || tools[t9n.Get("mail-format-bullets")].Active() || tools[t9n.Get("mail-format-underline")].Active() {
		t.Error("the toolbar shows other than an italic numbered line")
	}
	hs.do(func() { tools[t9n.Get("mail-format-numbered")].OnClick() })
	hs.run(func() {
		if kind, _ := m.text.Kind(); kind != richtext.Paragraph {
			t.Errorf("the line is %v after the numbered list's button twice", kind)
		}
	})
	if d := sendNow(t, hs, m); !strings.Contains(d.HTML, "<i>Steps</i>") || strings.Contains(d.HTML, "<ol>") {
		t.Fatalf("sent the HTML %q", d.HTML)
	}
}

func TestCtrlKLinksTheTextToAnAddressThatReadsAndNoOther(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "See the docs\n")
	hs.do(func() { m.text.Select(8, 12) })
	hs.composeKey(m, 'k', app.ModCtrl)
	var row *widgets.LinkRow
	hs.run(func() { row = hs.c.composer.format.linkRow })
	if !hs.visible(row) || hs.focus != widget.Widget(row.Entry) {
		t.Fatalf("Ctrl+K: the link row shown %t, focus %T", hs.visible(row), hs.focus)
	}
	hs.do(func() { row.Entry.SetText("not an address") })
	hs.key(row.Entry, xkb.KeyReturn, 0)
	hs.run(func() {
		if _, linked := m.text.Link(); linked || row.Problem.Text() != shelllocale.T("blocks-link-invalid") || !row.Visible() {
			t.Errorf("an address that does not read: linked %t, problem %q, row shown %t", linked, row.Problem.Text(), row.Visible())
		}
	})
	hs.do(func() { row.Entry.SetText("example.org/docs") })
	hs.key(row.Entry, xkb.KeyReturn, 0)
	hs.run(func() {
		l, linked := m.text.Link()
		at, _ := m.text.Selection()
		_, from, to, _ := m.text.Document().LinkAt(at)
		text := m.text.Document().Slice(from, to).Text()
		if !linked || l.String() != "https://example.org/docs" || text != "docs" || row.Visible() {
			t.Errorf("linked %t to %q over %q, row shown %t", linked, l.String(), text, row.Visible())
		}
	})
	if hs.focus != widget.Widget(m.text) {
		t.Errorf("focus %T after linking, want the text", hs.focus)
	}
	if d := sendNow(t, hs, m); !strings.Contains(d.HTML, `<a href="https://example.org/docs">docs</a>`) || !strings.HasPrefix(d.Text, "See the docs <https://example.org/docs>\n") {
		t.Fatalf("sent the text %q and the HTML %q", d.Text, d.HTML)
	}
}

func TestEscInTheLinkRowClosesItAndNotTheMessage(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "See\n")
	hs.composeKey(m, 'k', app.ModCtrl)
	var row *widgets.LinkRow
	hs.run(func() { row = hs.c.composer.format.linkRow })
	hs.key(row.Entry, xkb.KeyEscape, 0)
	if hs.closed(m) || hs.visible(row) || hs.focus != widget.Widget(m.text) {
		t.Fatalf("Esc in the link row: message closed %t, row shown %t, focus %T", hs.closed(m), hs.visible(row), hs.focus)
	}
	hs.composeKey(m, xkb.KeyEscape, 0)
	if !hs.closed(m) {
		t.Fatal("Esc in the text leaves the message open")
	}
}

func TestUnlinkingTakesTheLinkOffTheText(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "docs\n")
	hs.do(func() {
		m.text.Select(0, 4)
		m.text.SetLink(richtext.Link{})
	})
	hs.do(func() {
		l, err := richtext.ParseLink("https://example.org")
		if err != nil {
			t.Fatal(err)
		}
		m.text.SetLink(l)
		m.text.SetCaret(2)
	})
	hs.composeKey(m, 'k', app.ModCtrl)
	var row *widgets.LinkRow
	hs.run(func() {
		row = hs.c.composer.format.linkRow
		if row.Entry.Text() != "https://example.org" || !row.Unlink.Visible() {
			t.Errorf("the link row over a link reads %q, unlink shown %t", row.Entry.Text(), row.Unlink.Visible())
		}
	})
	hs.do(func() { row.Unlink.OnClick() })
	hs.run(func() {
		if _, linked := m.text.Link(); linked || m.text.Text() != "docs\n\n-- \nAda\nAnalyst\n" {
			t.Errorf("after unlinking: linked %t, text %q", linked, m.text.Text())
		}
	})
}

func TestAFormattedDraftResumesFormattedAndSavesItsHTML(t *testing.T) {
	f := composingMail(t)
	f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Drafts", Role: "drafts"})
	f.lists[FolderOf("work", "Drafts")] = []mailapi.Summary{summary(7, 70, 1, "Ada", "Half a thought", "seen", "draft")}
	f.compose().drafts[7] = mailapi.Resumed{Draft: mailapi.Draft{
		Account: "work", From: "ada@work.example", To: []mailapi.Address{{Addr: "grace@navy.example"}},
		Subject: "Half a thought", Text: "So far\r\n- one\r\n", HTML: "<html><body><div><b>So</b> far</div><ul><li>one</li></ul></body></html>\r\n", Replaces: 7,
	}}
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", "Drafts"))
	hs.do(func() { hs.c.messages.activated(0) })
	m := hs.composing(t)
	hs.run(func() {
		doc := m.text.Document()
		if doc.Text() != "So far\none" || doc.MarksIn(richtext.Pos{}, richtext.Pos{Offset: 2}) != richtext.Bold || doc.Block(1).Kind != richtext.Bullet {
			t.Fatalf("resumed %q, bold %v, the second line %v", doc.Text(), doc.MarksIn(richtext.Pos{}, richtext.Pos{Offset: 2}), doc.Block(1).Kind)
		}
	})
	hs.composeKey(m, 's', app.ModCtrl)
	saved := hs.mail.compose().saved
	if len(saved) != 1 || saved[0].Text != "So far\n- one" || !strings.Contains(saved[0].HTML, "<b>So</b>") || !strings.Contains(saved[0].HTML, "<ul><li>one</li></ul>") {
		t.Fatalf("saved %+v", saved)
	}
}

func TestChangingTheIdentityKeepsTheFormatting(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "Hello\n")
	hs.do(func() { m.text.Select(0, 5) })
	hs.composeKey(m, 'b', app.ModCtrl)
	hs.do(func() { m.choose(1) })
	hs.run(func() {
		doc := m.text.Document()
		if doc.Text() != "Hello\n\n-- \nThe list\n" || doc.MarksIn(richtext.Pos{}, richtext.Pos{Offset: 5}) != richtext.Bold {
			t.Fatalf("after the identity changed: %q, bold %v", doc.Text(), doc.MarksIn(richtext.Pos{}, richtext.Pos{Offset: 5}))
		}
	})
}
