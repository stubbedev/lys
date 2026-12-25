package compositor

import (
	"slices"
	"strconv"
	"testing"
)

func TestAFailedUpgradeLeadsTheNoticeAndTheConfigProblemsFillTheRest(t *testing.T) {
	failed := UpgradeFailure{Binary: "/nix/store/x-lys-wm/bin/lys-wm", Reason: "refused, nothing changed\nthe session is locked"}
	head := "lys-wm upgrade: this session still runs its old lys-wm, not /nix/store/x-lys-wm/bin/lys-wm; log out and in to run it"
	var messages []string
	for i := range 8 {
		messages = append(messages, "c.yaml:"+strconv.Itoa(i)+": unknown key")
	}
	c := &Compositor{upgradeFailure: failed, configProblems: ConfigProblems{Messages: messages}}
	want := []string{head, "refused, nothing changed; the session is locked", "lys-wm config: left out of what is running", "c.yaml:0: unknown key", "c.yaml:1: unknown key", "and 6 more: lysctl compositor problems"}
	if got := c.noticeLines(); !slices.Equal(got, want) {
		t.Fatalf("the notice reads %q, want %q", got, want)
	}
	if len(want) != noticeMaxLines {
		t.Fatalf("the notice has %d lines, want the most it holds, %d", len(want), noticeMaxLines)
	}

	c.upgradeFailure = UpgradeFailure{}
	if got := c.noticeLines(); len(got) != noticeMaxLines || got[0] != "lys-wm config: left out of what is running" || got[noticeMaxLines-1] != "and 4 more: lysctl compositor problems" {
		t.Fatalf("without a failed upgrade the notice reads %q", got)
	}

	c.configProblems = ConfigProblems{}
	if got := c.noticeLines(); len(got) != 0 {
		t.Fatalf("with nothing to say the notice reads %q", got)
	}
	c.upgradeFailure = failed
	if got := c.noticeLines(); !slices.Equal(got, want[:2]) {
		t.Fatalf("a failed upgrade alone reads %q, want %q", got, want[:2])
	}
}
