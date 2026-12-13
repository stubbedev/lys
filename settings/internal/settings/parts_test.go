package settings

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"

	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

func pageIDs(installed parts) []string {
	var out []string
	for _, s := range layout(config.Defaults(), installed) {
		for _, p := range s.pages {
			out = append(out, p.id)
		}
	}
	return out
}

func rowPaths(installed parts, page string) []string {
	p, ok := pageByID(layout(config.Defaults(), installed), page)
	if !ok {
		return nil
	}
	var out []string
	for _, s := range p.sections {
		for _, r := range s.flatRows() {
			out = append(out, settingPath(p, r))
		}
	}
	return out
}

func TestEachPartShowsOnlyItsOwnPagesAndRows(t *testing.T) {
	shellOnly, wmOnly, neither := parts{shell: true}, parts{wm: true}, parts{}
	for _, tc := range []struct {
		name          string
		installed     parts
		pages, absent []string
	}{
		{"both", bothParts, []string{"bar", "theme", "wm-windows", displaysID, "users"}, nil},
		{"lys-shell alone", shellOnly, []string{"bar", "theme", "notifications", "users", soundID, displaysID}, []string{"wm-windows", "wm-keyboard"}},
		{"lys-wm alone", wmOnly, []string{"wm-windows", "wm-keyboard", displaysID, "users", soundID, loginItemsID}, []string{"bar", "theme", "notifications", "lock"}},
		{"neither", neither, []string{"users", soundID, dateTimeID}, []string{"bar", "wm-windows", "lock"}},
	} {
		ids := pageIDs(tc.installed)
		for _, id := range tc.pages {
			if !slices.Contains(ids, id) {
				t.Errorf("%s: page %s is missing", tc.name, id)
			}
		}
		for _, id := range tc.absent {
			if slices.Contains(ids, id) {
				t.Errorf("%s: page %s is shown", tc.name, id)
			}
		}
	}
}

func TestAMixedPageKeepsTheRowsOfThePartsInstalled(t *testing.T) {
	if rows := rowPaths(parts{shell: true}, loginItemsID); slices.Contains(rows, "wm:autostart") {
		t.Errorf("lys-shell alone: login items list lys-wm's autostart: %v", rows)
	}
	if rows := rowPaths(parts{wm: true}, loginItemsID); !slices.Contains(rows, "wm:autostart") {
		t.Errorf("lys-wm alone: login items lack lys-wm's autostart: %v", rows)
	}
	if rows := rowPaths(parts{wm: true}, soundID); len(rows) != 0 {
		t.Errorf("lys-wm alone: the sound page shows lys-shell's alert rows %v", rows)
	}
	if rows := rowPaths(parts{shell: true}, soundID); !slices.Contains(rows, "modules.notifications.sounds") {
		t.Errorf("lys-shell alone: the sound page lacks its alert rows: %v", rows)
	}
}

func TestSearchAndSettingLinksFollowTheInstalledParts(t *testing.T) {
	if err := checkSetting(parts{shell: true}, "", "wm:gaps.inner"); err == nil {
		t.Error("lys-shell alone: a lys-wm setting link resolved")
	}
	if err := checkSetting(parts{wm: true}, "", "bar.location"); err == nil {
		t.Error("lys-wm alone: a lys-shell setting link resolved")
	}
	if err := checkSetting(bothParts, "", "wm:gaps.inner"); err != nil {
		t.Errorf("both: %v", err)
	}
	listed := 0
	for _, p := range pages(config.Defaults(), parts{wm: true}) {
		for _, s := range p.Settings {
			listed++
			if _, _, shell := config.LeafPath(s.Path); shell && !strings.HasPrefix(s.Path, wmSettingPrefix) {
				t.Errorf("lys-wm alone lists lys-shell's %s on %s", s.Path, p.ID)
			}
		}
	}
	if listed == 0 {
		t.Error("lys-wm alone lists no setting")
	}
}

func TestTheInstalledPartsAreWhatThePathHolds(t *testing.T) {
	on := map[string]bool{}
	h := host{env: func(string) string { return "" }, lookPath: func(program string) (string, error) {
		if on[program] {
			return "/bin/" + program, nil
		}
		return "", exec.ErrNotFound
	}}
	if got := h.installedParts(); got != (parts{}) {
		t.Fatalf("an empty PATH: %+v", got)
	}
	on[identity.Name] = true
	if got := h.installedParts(); got != (parts{shell: true}) {
		t.Fatalf("lys-shell on the PATH: %+v", got)
	}
	on[wmconfig.Program], on[treemanBinary] = true, true
	if got := h.installedParts(); got != (parts{shell: true, wm: true, treeman: true}) {
		t.Fatalf("every part on the PATH: %+v", got)
	}
}

func TestNotificationsHoldDoNotDisturbAndTheBellItsOwnPage(t *testing.T) {
	rows := rowPaths(bothParts, "notifications")
	for _, want := range []string{"modules.notifications.popup-position", "modules.notifications.dnd.schedule", notifyBlockPath} {
		if !slices.Contains(rows, want) {
			t.Errorf("the notifications page lacks %s", want)
		}
	}
	var bell []string
	spec, _ := pageByID(layout(config.Defaults(), bothParts), notificationBellID)
	for _, s := range spec.sections {
		for _, r := range s.flatRows() {
			bell = append(append(bell, r.path), r.also...)
		}
	}
	for _, path := range []string{"modules.notifications.icon-dnd", "modules.notifications.thresholds", "modules.notifications.left-click"} {
		if !slices.Contains(bell, path) {
			t.Errorf("the bell's page lacks %s", path)
		}
		if slices.Contains(rows, path) {
			t.Errorf("the notifications page still edits the bell's %s", path)
		}
	}
	p, _ := pageByID(layout(config.Defaults(), bothParts), "notifications")
	if !slices.ContainsFunc(relatedLinks(p), func(l pageLink) bool { return l.page == notificationBellID }) {
		t.Errorf("the notifications page links %v, not the bell's page", relatedLinks(p))
	}
	for _, gone := range []string{"focus", "notification"} {
		if slices.Contains(pageIDs(bothParts), gone) {
			t.Errorf("the %s page still shows beside notifications", gone)
		}
	}
}

func TestDisplaysShowsTheArrangementOnlyWithLysWM(t *testing.T) {
	shell, _ := pageByID(layout(config.Defaults(), parts{shell: true}), displaysID)
	rows := rowPaths(parts{shell: true}, displaysID)
	if shell.lead != nil || slices.ContainsFunc(rows, func(r string) bool { return strings.HasPrefix(r, "wm:") }) || !slices.Contains(rows, "general.tearing-mode") || !slices.Contains(rows, "modules.nightlight.temperature") {
		t.Errorf("lys-shell alone: lead %v, rows %v; want lys-shell's rows alone, its night light among them", shell.lead != nil, rows)
	}
	both, _ := pageByID(layout(config.Defaults(), bothParts), displaysID)
	if both.lead == nil || !slices.Contains(rowPaths(bothParts, displaysID), "wm:gpu") {
		t.Error("both: the arrangement or lys-wm's display rows are missing")
	}
}

func TestTheLidActionSitsWithTheIdleTimesWhenLysWMIsInstalled(t *testing.T) {
	if rows := rowPaths(bothParts, "idle"); !slices.Contains(rows, "wm:lid_action") {
		t.Errorf("both: the idle page lacks lys-wm's lid action: %v", rows)
	}
	if rows := rowPaths(bothParts, displaysID); slices.Contains(rows, "wm:lid_action") {
		t.Error("both: the lid action is still on Displays")
	}
	if rows := rowPaths(parts{shell: true}, "idle"); slices.Contains(rows, "wm:lid_action") {
		t.Errorf("lys-shell alone: the idle page shows lys-wm's lid action: %v", rows)
	}
	if err := checkSetting(bothParts, "idle", "wm:lid_action"); err != nil {
		t.Error(err)
	}
}
