package settings

import (
	"reflect"
	"testing"

	"github.com/stubbedev/lys/settings/internal/locale"
)

const (
	duringMeetingsPath = "modules.focus.during-meetings"
	meetingProfilePath = "modules.focus.meeting-profile"
)

func TestTheProfileOfAMeetingIsPickedAmongTheFocusProfiles(t *testing.T) {
	k := testKit(t, "launcher:\n  search:\n    focus-profiles:\n      - name: Deep Work\n      - name: Meetings\n")
	p := buildPage(k, focusPage(nil))
	row := rowOf(t, p, meetingProfilePath)
	if row.root.Visible() {
		t.Error("a profile is asked for while no session follows the meetings")
	}
	set(t, k, p, duringMeetingsPath, true)
	if !row.root.Visible() {
		t.Fatal("no profile is asked for")
	}
	c := row.ctl.(*focusProfileChoice)
	first := locale.T().Get("settings-focus-profile-first")
	if got := c.labels(); !reflect.DeepEqual(got, []string{first, "Deep Work", "Meetings"}) {
		t.Errorf("the profiles offered are %q", got)
	}
	c.choose(2)
	if got := k.store.value(meetingProfilePath); got != "Meetings" {
		t.Errorf("the profile kept is %v", got)
	}
	set(t, k, p, focusProfilesPath, []any{map[string]any{"name": "Writing"}})
	if got := c.labels(); len(got) != 3 || got[2] != "Writing" || !c.shown[0].kept {
		t.Errorf("with the profile gone the choice reads %q", got)
	}
	c.choose(1)
	if got := k.store.value(meetingProfilePath); got != nil {
		t.Errorf("the first profile is kept as %v", got)
	}
}
