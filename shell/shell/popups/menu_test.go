package popups

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAPopupsContextMenuRunsItsButtons(t *testing.T) {
	s := newSurface(t, config.Defaults().Notification)
	var looked []string
	s.p.look = func(path string, closed func()) error {
		looked = append(looked, path)
		closed()
		return nil
	}
	const pic = "/tmp/attached.png"
	attached := s.svc.Receive(notifications.Request{AppName: "chat", Summary: "Photo", Body: "a picture", Actions: []string{"default", "Open", "reply", "Reply"}, Hints: map[string]dbus.Variant{"image-path": dbus.MakeVariant(pic)}, ExpireTimeout: -1})
	plain := s.notify("mail", "Hello")
	s.sync()
	size := widget.Size{W: surfaceW, H: surfaceH}

	open, look, closeLabel := shelllocale.T("notification-open"), shelllocale.T("notification-look"), shelllocale.T("notification-popup-close")
	items := menutest.RightClick(t, s.host, s.card(attached).Root, size)
	if got, want := menutest.Labels(items), []string{open, "Reply", look, "", closeLabel}; !slices.Equal(got, want) {
		t.Fatalf("the attached popup's menu = %q, want %q", got, want)
	}
	plainItems := menutest.RightClick(t, s.host, s.card(plain).Root, size)
	if menutest.Entry(t, plainItems, open).Enabled() || menutest.Entry(t, plainItems, look).Enabled() {
		t.Error("a popup without a default action or an attachment offers Open or Quick Look")
	}

	menutest.Choose(t, items, look)
	if !slices.Equal(looked, []string{pic}) {
		t.Errorf("Quick Look looked at %q, want %q", looked, pic)
	}
	menutest.Choose(t, plainItems, closeLabel)
	s.sync()
	if c, ok := s.p.cards[plain]; ok && !c.leaving {
		t.Error("Close left the popup showing")
	}
}
