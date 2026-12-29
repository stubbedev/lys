package settings

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func mailPreview(t *testing.T, p *settingsPage) *livePreview {
	t.Helper()
	name := locale.T().Get("settings-mail-notification-preview")
	for _, lp := range partsIn[*livePreview](p) {
		if lp.root.AccessibleName() == name {
			return lp
		}
	}
	t.Fatal("the mail page previews no new mail notification")
	return nil
}

func previewTexts(w widget.Widget) []string {
	out := treetest.Labels(w)
	for _, r := range treetest.All[*widget.RichLabel](w) {
		out = append(out, r.Text())
	}
	return out
}

func TestTheMailNotificationIsPreviewedWithSampleWording(t *testing.T) {
	k := testKit(t, "modules:\n  mail:\n    notify: true\n    notify-summary: \"{{ new }} from {{ sender }}\"\n")
	p := buildPage(k, mailPage(nil))
	labels := previewTexts(mailPreview(t, p).widget())
	for _, want := range []string{"1 from Ada Lovelace", "Lunch on Friday?", shelllocale.Desktop().Get("notification-source-mail")} {
		if !slices.Contains(labels, want) {
			t.Errorf("the preview shows %q, want %q", labels, want)
		}
	}
	set(t, k, p, "modules.mail.notify-body", "{{ count }} unread")
	if labels := previewTexts(mailPreview(t, p).widget()); !slices.Contains(labels, "3 unread") {
		t.Errorf("after a new body the preview shows %q", labels)
	}
}

func TestMailNotificationsOffPreviewNoCard(t *testing.T) {
	k := testKit(t, "modules:\n  mail:\n    notify: false\n")
	p := buildPage(k, mailPage(nil))
	preview := mailPreview(t, p)
	if cards := treetest.WithClass(preview.widget(), "notification-popup-card"); len(cards) != 0 {
		t.Error("with notifications off the preview still draws a card")
	}
	if want := locale.T().Get("settings-mail-notification-preview-off"); !slices.Contains(treetest.Labels(preview.widget()), want) {
		t.Errorf("the preview says %q, want %q", treetest.Labels(preview.widget()), want)
	}
}

func TestTheMailNotificationWearsTheFirstAccountsIcon(t *testing.T) {
	m := config.DefaultsMail()
	if got := mailNotificationContent(m).Icon.Name; got != m.IconName {
		t.Errorf("without accounts the notification wears %q, want the module's %q", got, m.IconName)
	}
	icon := symbolic.Briefcase
	m.Accounts = []config.MailAccount{{ID: "work", Icon: &icon}, {ID: "home"}}
	if got := mailNotificationContent(m).Icon.Name; got != symbolic.Briefcase {
		t.Errorf("with accounts the notification wears %q, want the first account's", got)
	}
}

// With mail notifications off, the preview collapsed to a dim line that
// read as a third line of the section's description. It stays the
// screen the popup shows on, as tall, saying on a plate that the
// notifications are off, as the Notifications page's off popup does.
func TestMailNotificationsOffShowTheOffScreen(t *testing.T) {
	heights := map[bool]int{}
	for _, on := range []bool{true, false} {
		win := laidOutPage(t, fmt.Sprintf("modules:\n  mail:\n    notify: %v\n", on), "mail", 1000)
		preview := mailPreview(t, win.page)
		screens := treetest.All[*widget.DrawingArea](preview.widget())
		if len(screens) == 0 {
			t.Fatalf("notify %v: the preview draws no screen", on)
		}
		heights[on] = screens[0].Bounds().H
		if on {
			continue
		}
		off := treetest.LabelReading(t, preview.widget(), locale.T().Get("settings-mail-notification-preview-off"))
		if sb, ob := screens[0].Bounds(), off.Bounds(); ob.Y < sb.Y || ob.Y+ob.H > sb.Y+sb.H {
			t.Errorf("the off line at %v is not on the screen at %v", ob, sb)
		}
	}
	if heights[true] != heights[false] {
		t.Errorf("the screen is %dpx tall with notifications on, %dpx off", heights[true], heights[false])
	}
}
