package bar

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	layoutSender  = "Björn Langfeldt"
	layoutSubject = "[JIRA] Björn Langfeldt mentioned you"
)

func labelReading(t *testing.T, root widget.Widget, text string) *widget.Label {
	t.Helper()
	var found *widget.Label
	treetest.Walk(root, func(w widget.Widget) {
		if l, ok := w.(*widget.Label); ok && found == nil && l.Text() == text {
			found = l
		}
	})
	if found == nil {
		t.Fatalf("no label reads %q", text)
	}
	return found
}

func TestAPeekedMessageReadsInFullWithItsActionsUnderItsText(t *testing.T) {
	cfg := config.Defaults()
	ctx := styledContext(t, cfg)
	svc, _ := liveMailService(t, cfg.Mail, staticMail{
		unread:   1,
		accounts: []mailapi.Account{{ID: "work", Name: "Work", State: mailapi.StateOnline}},
		newest: map[string][]mailapi.Summary{
			"work/INBOX": {peekMessage(1, ctx.Clock.Now().Add(-time.Hour).Unix(), layoutSender, layoutSubject, "Björn Langfeldt mentioned you on KON-14777")},
		},
	})
	ctx.Mail = svc
	ctx.MailLook = func([]quicklook.Message, int) {}
	v := openView(t, ctx, mailDropdown).(*mailView)
	toggle(ctx, sectionNamed(t, v, "Work"))
	w, _, _ := dropdownDims(config.DropdownMail, ctx.Config)
	doOnLoopOf(ctx, func() {
		card := dropdownTree(dropdownPanel(config.DropdownMail, ctx.Config, v).content, ctx.Config)
		ctx.Theme.Attach(card)
		sz := widget.SizeWithinAsChild(card, widget.Size{W: w, H: 4000})
		card.Arrange(render.Rect{W: sz.W, H: sz.H})
		row := messageRows(sectionNamed(t, v, "Work"))[0]
		for _, text := range []string{layoutSender, layoutSubject} {
			l := labelReading(t, row, text)
			if natural := widget.SizeWithinAsChild(l, widget.Size{W: 4000, H: 4000}); l.Bounds().W < natural.W {
				t.Errorf("%q has %dpx of the %dpx it needs", text, l.Bounds().W, natural.W)
			}
		}
		text := labelReading(t, row, layoutSubject).Bounds()
		for _, class := range []string{"mail-look", "mail-mark-read", "mail-archive"} {
			b := treetest.WithClass(row, class)[0].(*widget.Button)
			if b.Bounds().Y < text.Y+text.H {
				t.Errorf("the %s action at %v sits beside the text ending at y %d, not under it", class, b.Bounds(), text.Y+text.H)
			}
			if b.Bounds().W == 0 {
				t.Errorf("the %s action is laid out empty", class)
			}
		}
	})
}
