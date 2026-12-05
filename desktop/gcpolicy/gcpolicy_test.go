package gcpolicy

import (
	"bytes"
	"math"
	"os/exec"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"strings"
	"testing"
)

const importPath = "github.com/stubbedev/lys/desktop/gcpolicy"

var guiCommands = []string{
	"github.com/stubbedev/lys/wm/cmd/lys-wm",
	"github.com/stubbedev/lys/shell/cmd/lys-shell",
	"github.com/stubbedev/lys/login/cmd/lys-login",
	"github.com/stubbedev/lys/settings/cmd/lys-settings",
	"github.com/stubbedev/lys/files/cmd/lys-files",
	"github.com/stubbedev/lys/viewer/cmd/lys-viewer",
	"github.com/stubbedev/lys/splash/cmd/lys-splash",
}

func collector(t *testing.T) (percent, limit int64) {
	t.Helper()
	samples := []metrics.Sample{{Name: "/gc/gogc:percent"}, {Name: "/gc/gomemlimit:bytes"}}
	metrics.Read(samples)
	for _, s := range samples {
		if s.Value.Kind() != metrics.KindUint64 {
			t.Fatalf("metric %s has kind %v", s.Name, s.Value.Kind())
		}
	}
	return int64(samples[0].Value.Uint64()), int64(samples[1].Value.Uint64())
}

func baseline(t *testing.T, percent, limit int64) {
	t.Helper()
	oldPercent := debug.SetGCPercent(int(percent))
	oldLimit := debug.SetMemoryLimit(limit)
	t.Cleanup(func() {
		debug.SetGCPercent(oldPercent)
		debug.SetMemoryLimit(oldLimit)
	})
}

func TestApplySetsTheRolesPercentAndLimit(t *testing.T) {
	for _, role := range []Role{Compositor, Resident, Application} {
		t.Setenv(gcPercentVar, "")
		t.Setenv(memoryLimitVar, "")
		baseline(t, 100, math.MaxInt64)
		Apply(role)
		percent, limit := collector(t)
		if percent != Percent || limit != role.MemoryLimit() {
			t.Errorf("role %d: GC percent %d and memory limit %d, want %d and %d", role, percent, limit, Percent, role.MemoryLimit())
		}
	}
}

func TestTheRolesLimitsDiffer(t *testing.T) {
	limits := []int64{Compositor.MemoryLimit(), Resident.MemoryLimit(), Application.MemoryLimit()}
	slices.Sort(limits)
	if len(slices.Compact(limits)) != 3 {
		t.Errorf("memory limits %v are not one per role", limits)
	}
}

func TestApplyLeavesWhatTheEnvironmentNames(t *testing.T) {
	cases := []struct {
		name, gogc, gomemlimit string
		wantPercent, wantLimit int64
	}{
		{"both", "50", "300MiB", 50, 300 << 20},
		{"GOGC", "50", "", 50, Resident.MemoryLimit()},
		{"GOMEMLIMIT", "", "300MiB", Percent, 300 << 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(gcPercentVar, c.gogc)
			t.Setenv(memoryLimitVar, c.gomemlimit)
			baseline(t, 50, 300<<20)
			Apply(Resident)
			percent, limit := collector(t)
			if percent != c.wantPercent || limit != c.wantLimit {
				t.Errorf("GOGC=%q GOMEMLIMIT=%q: GC percent %d and memory limit %d, want %d and %d", c.gogc, c.gomemlimit, percent, limit, c.wantPercent, c.wantLimit)
			}
		})
	}
}

func TestAnUnknownRolePanicsBeforeSettingAnything(t *testing.T) {
	t.Setenv(gcPercentVar, "")
	t.Setenv(memoryLimitVar, "")
	baseline(t, 100, math.MaxInt64)
	defer func() {
		if recover() == nil {
			t.Error("Apply(Role(0)) did not panic")
		}
		if percent, limit := collector(t); percent != 100 || limit != math.MaxInt64 {
			t.Errorf("after the panic: GC percent %d and memory limit %d, want 100 and unlimited", percent, limit)
		}
	}()
	Apply(Role(0))
}

func TestEveryGUICommandAppliesThePolicy(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("the go tool is needed to list the commands' imports: %v", err)
	}
	args := append([]string{"list", "-f", `{{.ImportPath}} {{join .Imports " "}}`}, guiCommands...)
	list := exec.Command(gobin, args...)
	var stderr bytes.Buffer
	list.Stderr = &stderr
	out, err := list.Output()
	if err != nil {
		t.Fatalf("go list: %v: %s", err, stderr.Bytes())
	}
	listed := 0
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		listed++
		if !slices.Contains(fields[1:], importPath) {
			t.Errorf("%s does not import %s", fields[0], importPath)
		}
	}
	if listed != len(guiCommands) {
		t.Errorf("go list listed %d commands, want %d", listed, len(guiCommands))
	}
}
