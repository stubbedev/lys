package search

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/sysinfo"
)

// Machine is what the System answer reads: the kernel's counters, the
// path whose disk it measures (the home), and Sample, which waits
// between the two readings CPU usage is measured over.
type Machine struct {
	Kernel sysinfo.Kernel
	Disk   string
	Sample func()
}

// systemInfoWords are the queries the System answer answers.
var systemInfoWords = [...]string{"system", "sysinfo", "system info", "cpu", "memory", "ram", "disk", "uptime"}

// topConsumers is how many of the processes using the most memory the
// System answer names.
const topConsumers = 3

var iconSystemInfo launcher.Icon = launcher.IconName(symbolic.Activity)

// SystemInfo answers `system`, `cpu`, `memory`, `disk` and `uptime`
// with the machine's load in the preview pane, read only once the row is
// selected, and Kill Process for the processes using the most. Any other
// query costs a few comparisons.
type SystemInfo struct {
	machine Machine
	// procRoot is where the processes are listed; processes builds the
	// level that ends them.
	procRoot  string
	processes func() *Level
}

// NewSystemInfo reads machine and the processes under procRoot, ending
// them in the level processes builds.
func NewSystemInfo(machine Machine, procRoot string, processes func() *Level) *SystemInfo {
	return &SystemInfo{machine: machine, procRoot: procRoot, processes: processes}
}

// Spec implements Provider.
func (*SystemInfo) Spec() Spec { return Spec{Section: SectionAnswer} }

// systemInfoRow is the answer's data.
type systemInfoRow struct{}

// Answer implements Answerer.
func (s *SystemInfo) Answer(query string) []Entry {
	q := strings.TrimSpace(query)
	asked := false
	for _, w := range systemInfoWords {
		if strings.EqualFold(q, w) {
			asked = true
			break
		}
	}
	if !asked {
		return nil
	}
	return []Entry{{
		ID: "sysinfo", Title: shelllocale.T("launcher-sysinfo-title"), Subtitle: shelllocale.T("launcher-sysinfo-subtitle"), Icon: iconSystemInfo,
		Preview: launcher.Preview{LoadsText: true, Load: func() ([]byte, error) {
			text, err := s.report()
			return []byte(text), err
		}},
		Data: systemInfoRow{},
	}}
}

// report is the machine's load as the preview shows it: CPU, memory,
// the disk, uptime, and the processes using the most memory. A counter
// that cannot be read is left out, said in the log.
func (s *SystemInfo) report() (string, error) {
	loader := shelllocale.Desktop()
	m := s.machine
	var lines []string
	if usage, err := cpuUsage(m); err == nil {
		lines = append(lines, shelllocale.T("launcher-sysinfo-cpu", i18n.Str("percent", loader.Decimal(float64(usage), 0))))
	} else {
		logRead(context.Background(), "the CPU counters", err)
	}
	mem := m.Kernel.MemoryReader()
	defer mem.Close()
	if memory, err := mem.Read(); err == nil {
		lines = append(lines, shelllocale.T("launcher-sysinfo-memory", i18n.Str("used", loader.ByteSize(memory.Used())), i18n.Str("capacity", loader.ByteSize(memory.Total))))
	} else {
		logRead(context.Background(), "the memory counters", err)
	}
	if d, ok := m.Kernel.DiskOf(m.Disk); ok {
		lines = append(lines, shelllocale.T("launcher-sysinfo-disk", i18n.Str("mount", d.MountPoint), i18n.Str("used", loader.ByteSize(d.UsedBytes)), i18n.Str("capacity", loader.ByteSize(d.TotalBytes))))
	}
	if up, err := m.Kernel.Uptime(); err == nil {
		lines = append(lines, shelllocale.T("launcher-sysinfo-uptime", i18n.Str("time", uptimeText(up))))
	} else {
		logRead(context.Background(), "the uptime", err)
	}
	procs, err := listProcesses(s.procRoot, uint32(os.Getuid()), nil) //nolint:gosec // a uid fits
	if err != nil {
		logRead(context.Background(), "the processes", err)
	}
	if len(procs) > 0 {
		names := make([]string, 0, topConsumers)
		for _, p := range procs[:min(len(procs), topConsumers)] {
			names = append(names, shelllocale.T("launcher-sysinfo-process", i18n.Str("name", p.name), i18n.Str("memory", loader.ByteSize(p.rss))))
		}
		lines = append(lines, shelllocale.T("launcher-sysinfo-top", i18n.Str("processes", strings.Join(names, ", "))))
	}
	if len(lines) == 0 {
		return "", errNoCounters
	}
	return strings.Join(lines, "\n"), nil
}

// errNoCounters is a machine none of whose counters could be read.
var errNoCounters = errors.New("none of the machine's counters could be read")

// cpuUsage is the CPU's usage between two readings m.Sample waits
// between.
func cpuUsage(m Machine) (float32, error) {
	cpu, err := m.Kernel.MeasureCPU(sysinfo.CPUConfig{OmitFrequency: true, OmitTemperature: true}, func() error {
		m.Sample()
		return nil
	})
	return cpu.UsagePercent, err
}

// uptimeText is d in days, hours and minutes.
func uptimeText(d time.Duration) string {
	minutes := int64(d / time.Minute)
	return shelllocale.T("launcher-sysinfo-uptime-value", i18n.Int("days", minutes/(24*60)), i18n.Int("hours", minutes/60%24), i18n.Int("minutes", minutes%60))
}

// Actions implements Provider: Kill Process, the processes using the
// most memory first.
func (s *SystemInfo) Actions(e Entry) []Action {
	if _, ok := e.Data.(systemInfoRow); !ok {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-kill-process"), Icon: symbolic.Close, Run: func(context.Context) Outcome {
		return Push{Level: s.processes()}
	}}}
}
