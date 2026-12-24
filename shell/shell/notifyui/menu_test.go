package notifyui

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMenuOffersWhatTheSurfaceRuns(t *testing.T) {
	var ran []string
	cmd := Commands{
		Open:         func() { ran = append(ran, "open") },
		Action:       func(id string) { ran = append(ran, id) },
		Dismiss:      func() { ran = append(ran, "dismiss") },
		DismissLabel: "Close",
	}
	looking := cmd
	looking.Look = func() { ran = append(ran, "look") }
	open, look := shelllocale.T("notification-open"), shelllocale.T("notification-look")
	for _, tc := range []struct {
		name    string
		actions []string
		cmd     Commands
		labels  []string
		enabled []bool
	}{
		{"actions and an attachment", []string{"default", "Open", "reply", "Reply", "inline-reply", "Reply inline"}, looking, []string{open, "Reply", look, "", "Close"}, []bool{true, true, true, true, true}},
		{"nothing but closing", nil, cmd, []string{open, look, "", "Close"}, []bool{false, false, true, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := &notifications.Notification{ID: 1, Actions: notifications.ParseActions(tc.actions)}
			items := Menu(n, tc.cmd)
			labels := make([]string, len(items))
			enabled := make([]bool, len(items))
			for i, it := range items {
				labels[i], enabled[i] = it.Label, it.Enabled()
			}
			if !slices.Equal(labels, tc.labels) || !slices.Equal(enabled, tc.enabled) {
				t.Fatalf("Menu = %q enabled %v, want %q enabled %v", labels, enabled, tc.labels, tc.enabled)
			}
			ran = nil
			for _, it := range items {
				if it.Kind != widget.ItemSeparator && it.Enabled() {
					it.Run()()
				}
			}
			want := []string{"dismiss"}
			if tc.cmd.Look != nil {
				want = []string{"open", "reply", "look", "dismiss"}
			}
			if !slices.Equal(ran, want) {
				t.Errorf("the enabled entries ran %q, want %q", ran, want)
			}
		})
	}
}
