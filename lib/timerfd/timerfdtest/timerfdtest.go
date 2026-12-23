// Package timerfdtest puts the machine to sleep under a test of a clock, in
// the VM that runs those tests.
package timerfdtest

import (
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/timerfd"
)

const leastSleep = 2 * time.Second

// Sleep takes the kernel through its whole suspend and resume of its core,
// timekeeping included, then back, short of the firmware a VM cannot return
// from. It fails the test unless the machine slept, and returns how long.
func Sleep(t testing.TB) time.Duration {
	t.Helper()
	awake, boot := time.Now(), timerfd.SinceBoot()
	for _, step := range [][2]string{{"pm_test", "core"}, {"state", "mem"}, {"pm_test", "none"}} {
		if err := os.WriteFile("/sys/power/"+step[0], []byte(step[1]), 0o600); err != nil {
			t.Fatalf("write %s to /sys/power/%s: %v", step[1], step[0], err)
		}
	}
	slept := time.Duration(timerfd.SinceBoot()-boot) - time.Since(awake)
	if slept < leastSleep {
		t.Fatalf("slept %v in boot time: the machine did not sleep", slept)
	}
	return slept
}
