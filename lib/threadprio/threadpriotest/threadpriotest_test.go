package threadpriotest

import (
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestTheDemotionTestSkipsOnlyWhereTheThreadCannotBeDemoted(t *testing.T) {
	cases := []struct {
		name  string
		start uint32
		probe error
		skip  bool
		fail  bool
	}{
		{"a demotable thread runs", unix.SCHED_NORMAL, nil, false, false},
		{"an idle thread that may leave runs", unix.SCHED_IDLE, nil, false, false},
		{"an idle thread refused skips", unix.SCHED_IDLE, unix.EPERM, true, false},
		{"a normal thread refused skips", unix.SCHED_NORMAL, unix.EPERM, true, false},
		{"another error fails", unix.SCHED_NORMAL, unix.EINVAL, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reason, err := demotionUnavailable(c.start, c.probe)
			if (err != nil) != c.fail {
				t.Fatalf("error %v, want failure %v", err, c.fail)
			}
			if (reason != "") != c.skip {
				t.Fatalf("skip reason %q, want skip %v", reason, c.skip)
			}
			if c.start == unix.SCHED_IDLE && c.skip && !strings.Contains(reason, "SCHED_IDLE") {
				t.Fatalf("the reason does not name SCHED_IDLE: %q", reason)
			}
		})
	}
}
