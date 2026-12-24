package main

import (
	"flag"
	"testing"

	"github.com/stubbedev/lys/login/internal/dm"
	"github.com/stubbedev/lys/login/program"
)

func TestAWorkerOfNoKnownKindIsAUsageError(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"Greeter"}} {
		if got := worker(args); got != 2 {
			t.Errorf("worker(%q) = %d, want 2", args, got)
		}
	}
}

func TestAGreeterWorkerWithoutACompositorIsAUsageError(t *testing.T) {
	if got := worker([]string{string(dm.GreeterWorker), "--service", program.Login}); got != 2 {
		t.Errorf("a greeter worker without a compositor command = %d, want 2", got)
	}
}

// The unit starts the daemon with --splash, and the daemon hands it to the
// greeter's worker: a flag that only the worker defines fails the daemon at
// startup, which is a login that never comes up (run 48308907015).
func TestTheDaemonAndItsWorkerBothKnowTheSplash(t *testing.T) {
	for _, args := range [][]string{{"--splash", "/usr/bin/lys-splash"}, {"--splash=/usr/bin/lys-splash"}} {
		fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
		wo := workerFlags(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatalf("the daemon refuses %q: %v", args, err)
		}
		if wo.Splash != "/usr/bin/lys-splash" {
			t.Errorf("the daemon parsed %q to Splash %q", args, wo.Splash)
		}
		fs = flag.NewFlagSet("worker greeter", flag.ContinueOnError)
		wo = workerFlags(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatalf("the greeter's worker refuses %q: %v", args, err)
		}
		if wo.Splash != "/usr/bin/lys-splash" {
			t.Errorf("the greeter's worker parsed %q to Splash %q", args, wo.Splash)
		}
	}
}
