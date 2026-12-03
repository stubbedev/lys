package sleepcheck

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/power/internal/supply"
)

var tigerLakeModes = []string{"S0i2.0", "S0i2.1", "S0i3.0", "S0i3.1", "S0i3.2"}

type element struct {
	pmc      int
	name     string
	required bool
}

func substateRequirements(modes []string, elements []element) string {
	var b strings.Builder
	pmc := -1
	for _, e := range elements {
		if e.pmc != pmc {
			pmc = e.pmc
			fmt.Fprintf(&b, "%40s |", "Element")
			for _, m := range modes {
				fmt.Fprintf(&b, " %9s |", m)
			}
			fmt.Fprintf(&b, " %9s |", "Status")
			fmt.Fprintf(&b, " %11s |\n", "Live Status")
		}
		fmt.Fprintf(&b, "pmc%d: %34s |", e.pmc, e.name)
		for range modes {
			cell := " "
			if e.required {
				cell = "Required"
			}
			fmt.Fprintf(&b, " %9s |", cell)
		}
		fmt.Fprintf(&b, " %9s |", "Yes")
		fmt.Fprintf(&b, " %11s |\n", " ")
	}
	return b.String()
}

var tigerLakeElements = []element{
	{0, "USB2PLL_OFF_STS", true},
	{0, "PCIe/USB3.1_Gen2PLL_OFF_STS", true},
	{0, "SATAPLL_OFF_STS", false},
	{0, "xHCI_PG_STS", true},
	{0, "GBE_PG_STS", false},
}

var meteorLakeElements = []element{
	{0, "SOC_XTAL_OFF_STS", true},
	{0, "XHCI_D3_STS", true},
	{0, "ISH_PGD0_PG_STS", false},
	{1, "XHCI_D3_STS", true},
	{1, "PMC_PGD0_PG_STS", true},
	{1, "SOC_XTAL_OFF_STS", true},
}

func kmsgEscape(msg string) string {
	var b strings.Builder
	for i := range len(msg) {
		if c := msg[i]; c < ' ' || c >= 127 || c == '\\' {
			fmt.Fprintf(&b, `\x%02x`, c)
			continue
		}
		b.WriteByte(msg[i])
	}
	return b.String()
}

type kmsg struct {
	b   strings.Builder
	seq uint64
}

func (k *kmsg) log(prio int, msg string) uint64 {
	k.seq++
	fmt.Fprintf(&k.b, "%d,%d,%d,-;%s\n", prio, k.seq, k.seq*1000, kmsgEscape(msg))
	return k.seq
}

func (k *kmsg) pmc(level int, format string, args ...any) uint64 {
	seq := k.log(level, "intel_pmc_core INT33A1:00: "+strings.TrimSuffix(fmt.Sprintf(format, args...), "\n"))
	k.b.WriteString(" SUBSYSTEM=platform\n DEVICE=+platform:INT33A1:00\n")
	return seq
}

func (k *kmsg) failedS0ix(elements []element, met map[string]bool) uint64 {
	seq := k.pmc(4, "CPU did not enter SLP_S0!!! (S0ix cnt=%d)\n", 4242)
	pmc := -1
	for _, e := range elements {
		if e.pmc != pmc {
			pmc = e.pmc
			k.pmc(6, "\nPMC%d:LPM_%s_%d:\t0x%x\n", pmc, "STATUS", 0, 0x5a5a)
		}
		bit := 0
		if met[fmt.Sprintf("pmc%d/%s", e.pmc, e.name)] {
			bit = 1
		}
		k.pmc(6, "PMC%d:%-30s %-30d\n", e.pmc, e.name, bit)
	}
	return seq
}

func (k *kmsg) failedPackageC10() uint64 {
	seq := k.pmc(6, "CPU did not enter %s!!! (%s cnt=0x%x)\n", "Package C10", "Package C10", 0x1234)
	k.pmc(6, "Prev %s cnt = 0x%x, Current %s cnt = 0x%x\n", "Package C10", 0x1234, "Package C10", 0x1234)
	return seq
}

// lunarlakeC10Verdict is what this repository's Lunar Lake laptop logs
// as it resumes: every package C-state count it names reads zero.
func (k *kmsg) lunarlakeC10Verdict() uint64 {
	seq := k.pmc(6, "CPU did not enter %s!!! (%s cnt=0x%x)\n", "Package C10", "Package C10", 0)
	for _, state := range []string{"Package C2", "Package C3", "Package C6", "Package C7", "Package C8", "Package C9", "Package C10"} {
		k.pmc(6, "Prev %s cnt = 0x%x, Current %s cnt = 0x%x\n", state, 0, state, 0)
	}
	return seq
}

func (k *kmsg) file(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kmsg")
	if err := os.WriteFile(path, []byte(k.b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheRequiredElementsAreThePrimaryPMCsRequiredOnes(t *testing.T) {
	for name, tc := range map[string]struct {
		table string
		want  map[string]bool
	}{
		"Tiger Lake":  {substateRequirements(tigerLakeModes, tigerLakeElements), map[string]bool{"USB2PLL_OFF_STS": true, "PCIe/USB3.1_Gen2PLL_OFF_STS": true, "xHCI_PG_STS": true}},
		"Meteor Lake": {substateRequirements([]string{"S0i2.0", "S0i2.1", "S0i2.2"}, meteorLakeElements), map[string]bool{"SOC_XTAL_OFF_STS": true, "XHCI_D3_STS": true}},
	} {
		got, err := ParseRequiredElements(tc.table)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: ParseRequiredElements = %v, %v; want %v", name, got, err, tc.want)
		}
	}
	header := substateRequirements(tigerLakeModes, tigerLakeElements[:1])
	header = header[:strings.IndexByte(header, '\n')+1]
	for _, bad := range []string{
		"",
		"pmc0: USB2PLL_OFF_STS | Required | Yes | |\n",
		"Element | S0i2.0 | Status |\n",
		header + "pmc0: USB2PLL_OFF_STS | Required |\n",
		header + "USB2PLL_OFF_STS | Required | Required | Required | Required | Required | Yes | |\n",
		header + "pmcx: USB2PLL_OFF_STS | Required | Required | Required | Required | Required | Yes | |\n",
		header + "pmc0: | Required | Required | Required | Required | Required | Yes | |\n",
	} {
		if got, err := ParseRequiredElements(bad); err == nil {
			t.Errorf("ParseRequiredElements(%q) = %v, want an error", bad, got)
		}
	}
}

func s0ixLogProbe(t *testing.T, param string, elements []element, log *kmsg) Probe {
	t.Helper()
	sys := t.TempDir()
	files := map[string]string{substatesPath: substateRequirements(tigerLakeModes, elements)}
	if param != "" {
		files[s0ixWarnParam] = param + "\n"
	}
	write(t, sys, files)
	supplies := t.TempDir()
	write(t, supplies, map[string]string{"AC/type": "Mains", "AC/online": "1\n"})
	return Probe{Sys: sys, Kmsg: log.file(t), Supply: supply.Supply{Dir: supplies}}
}

func TestTheFailedS0ixAttemptsAreReadFromTheKernelLog(t *testing.T) {
	var log kmsg
	log.log(6, "PM: suspend entry (s2idle)")
	first := log.failedS0ix(tigerLakeElements, map[string]bool{"pmc0/USB2PLL_OFF_STS": true})
	log.log(6, "PM: suspend exit")
	log.log(14, "intel_pmc_core INT33A1:00: CPU did not enter SLP_S0!!! (S0ix cnt=1)")
	log.log(14, "intel_pmc_core INT33A1:00: PMC0:USB2PLL_OFF_STS 0")
	second := log.failedPackageC10()
	third := log.failedS0ix(tigerLakeElements, map[string]bool{"pmc0/USB2PLL_OFF_STS": true, "pmc0/PCIe/USB3.1_Gen2PLL_OFF_STS": true, "pmc0/xHCI_PG_STS": true})
	got, err := s0ixLogProbe(t, "Y", tigerLakeElements, &log).Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	want := []S0ixFailure{
		{Seq: first, Blockers: []string{"PCIe/USB3.1_Gen2PLL_OFF_STS", "xHCI_PG_STS"}},
		{Seq: second, Blockers: []string{"Package C10"}},
		{Seq: third},
	}
	if !reflect.DeepEqual(got.S0ixFailures, want) {
		t.Errorf("the failed S0ix attempts are %+v, want %+v: the required unmet elements of each, and nothing userspace wrote", got.S0ixFailures, want)
	}
}

func TestOnlyThePrimaryPMCsLinesOfAMultiPMCDumpAreRead(t *testing.T) {
	var log kmsg
	seq := log.failedS0ix(meteorLakeElements, map[string]bool{"pmc0/SOC_XTAL_OFF_STS": true, "pmc1/XHCI_D3_STS": true})
	got, err := s0ixLogProbe(t, "Y", meteorLakeElements, &log).Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	if want := []S0ixFailure{{Seq: seq, Blockers: []string{"XHCI_D3_STS"}}}; !reflect.DeepEqual(got.S0ixFailures, want) {
		t.Errorf("a Meteor Lake dump reads %+v, want %+v: pmc1's lines carry pmc0's names and are left out", got.S0ixFailures, want)
	}
}

func TestAPackageCStateVerdictWhoseCountsAllReadZeroNamesNoBlocker(t *testing.T) {
	var log kmsg
	seq := log.lunarlakeC10Verdict()
	got, err := s0ixLogProbe(t, "Y", tigerLakeElements, &log).Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	if want := []S0ixFailure{{Seq: seq}}; !reflect.DeepEqual(got.S0ixFailures, want) {
		t.Errorf("a verdict whose counts all read zero is %+v, want %+v: those counters say nothing about this sleep", got.S0ixFailures, want)
	}
	var moved kmsg
	moved.lunarlakeC10Verdict()
	moved.pmc(6, "Prev %s cnt = 0x%x, Current %s cnt = 0x%x\n", "Package C10", 0x1234, "Package C10", 0x1234)
	got, err = s0ixLogProbe(t, "Y", tigerLakeElements, &moved).Snapshot(slept)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Package C10"}; len(got.S0ixFailures) != 1 || !slices.Equal(got.S0ixFailures[0].Blockers, want) {
		t.Errorf("a verdict whose counts moved is %+v, want its blocker %v", got.S0ixFailures, want)
	}
}

func TestWithoutTheKernelsS0ixLogThereAreNoFailures(t *testing.T) {
	var log kmsg
	log.failedS0ix(tigerLakeElements, nil)
	untabled := s0ixLogProbe(t, "Y", tigerLakeElements, &log)
	if err := os.Remove(filepath.Join(untabled.Sys, substatesPath)); err != nil {
		t.Fatal(err)
	}
	for name, probe := range map[string]Probe{
		"the warning off":       s0ixLogProbe(t, "N", tigerLakeElements, &log),
		"no pmc_core":           s0ixLogProbe(t, "", tigerLakeElements, &log),
		"no requirements table": untabled,
	} {
		got, err := probe.Snapshot(slept)
		if err != nil || got.S0ixFailures != nil {
			t.Errorf("%s: the failed S0ix attempts are %+v, %v; want none recorded", name, got.S0ixFailures, err)
		}
	}
	counted := s0ixLogProbe(t, "Y", tigerLakeElements, &log)
	write(t, counted.Sys, map[string]string{s0ixBlockPath: lunarLakeS0ixBlocker(0, 0, 0, 0, 0, 0, 0)})
	if got, err := counted.Snapshot(slept); err != nil || got.S0ixFailures != nil || got.S0ixBlocks == nil {
		t.Errorf("with s0ix_blocker the snapshot reads %+v, %v; want its counters and no log", got, err)
	}
	empty := s0ixLogProbe(t, "Y", tigerLakeElements, &kmsg{})
	if got, err := empty.Snapshot(slept); err != nil || got.S0ixFailures == nil || len(got.S0ixFailures) != 0 {
		t.Errorf("a log without failures reads %#v, %v; want a record of none", got.S0ixFailures, err)
	}
}

func TestAKernelLogThatCannotBeReadFailsTheSnapshot(t *testing.T) {
	for name, content := range map[string]string{
		"no header":         "intel_pmc_core INT33A1:00: PMC0:USB2PLL_OFF_STS 0\n",
		"a bad sequence":    "6,x,1,-;PM: suspend entry\n",
		"a bad escape":      "6,1,1,-;PM: \\xzz\n",
		"a record cut off":  "6,1,1,-;PM: suspend entry",
		"an escape cut off": "6,1,1,-;PM: \\x0\n",
	} {
		probe := s0ixLogProbe(t, "Y", tigerLakeElements, &kmsg{})
		if err := os.WriteFile(probe.Kmsg, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := probe.Snapshot(slept); err == nil || !strings.Contains(err.Error(), probe.Kmsg) {
			t.Errorf("%s: Snapshot = %v, want an error naming %s", name, err, probe.Kmsg)
		}
	}
	probe := s0ixLogProbe(t, "Y", tigerLakeElements, &kmsg{})
	probe.Kmsg = filepath.Join(t.TempDir(), "missing")
	if _, err := probe.Snapshot(slept); err == nil {
		t.Error("a kernel log that is not there read as one without failures")
	}
}

func TestTheBlockersAreThoseOfTheAttemptsThatFailedDuringTheSleep(t *testing.T) {
	long := slept.Add(4 * time.Hour)
	earlier := S0ixFailure{Seq: 10, Blockers: []string{"GBE_PG_STS"}}
	for _, tc := range []struct {
		name          string
		before, after []S0ixFailure
		want          []string
	}{
		{"failed twice", []S0ixFailure{earlier}, []S0ixFailure{earlier, {Seq: 40, Blockers: []string{"xHCI_PG_STS", "USB2PLL_OFF_STS"}}, {Seq: 90, Blockers: []string{"xHCI_PG_STS"}}}, []string{"xHCI_PG_STS", "USB2PLL_OFF_STS"}},
		{"first failure of the boot", []S0ixFailure{}, []S0ixFailure{{Seq: 40, Blockers: []string{"Package C10"}}}, []string{"Package C10"}},
		{"the earlier one dropped from the log", []S0ixFailure{earlier}, []S0ixFailure{{Seq: 40, Blockers: []string{"xHCI_PG_STS"}}}, []string{"xHCI_PG_STS"}},
		{"nothing failed during the sleep", []S0ixFailure{earlier}, []S0ixFailure{earlier}, nil},
		{"read only after waking", nil, []S0ixFailure{earlier, {Seq: 40, Blockers: []string{"xHCI_PG_STS"}}}, nil},
		{"no log on the platform", nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := snap(slept, 0, 50_000_000), snap(long, 0, 49_000_000)
			before.S0ixFailures, after.S0ixFailures = tc.before, tc.after
			if r := Assess(before, after); !slices.Equal(r.Blockers, tc.want) {
				t.Errorf("kept shallow by %v, want %v", r.Blockers, tc.want)
			}
		})
	}
}

func TestTheS0ixWarningIsTurnedOnOnlyWhereItIsTheRecord(t *testing.T) {
	read := func(t *testing.T, sys string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(sys, s0ixWarnParam))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"Tiger Lake", map[string]string{substatesPath: substateRequirements(tigerLakeModes, tigerLakeElements)}, "Y"},
		{"Lunar Lake", map[string]string{substatesPath: substateRequirements(tigerLakeModes, tigerLakeElements), s0ixBlockPath: lunarLakeS0ixBlocker(0, 0, 0, 0, 0, 0, 0)}, "N\n"},
		{"no requirements table", map[string]string{}, "N\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys := t.TempDir()
			tc.files[s0ixWarnParam] = "N\n"
			write(t, sys, tc.files)
			if err := (Probe{Sys: sys}).LogS0ixFailures(); err != nil {
				t.Fatal(err)
			}
			if got := read(t, sys); got != tc.want {
				t.Errorf("warn_on_s0ix_failures reads %q, want %q", got, tc.want)
			}
		})
	}
	sys := t.TempDir()
	write(t, sys, map[string]string{substatesPath: substateRequirements(tigerLakeModes, tigerLakeElements)})
	if err := (Probe{Sys: sys}).LogS0ixFailures(); err != nil {
		t.Errorf("without pmc_core's parameter LogS0ixFailures = %v, want nothing to do", err)
	}
	if _, err := os.Stat(filepath.Join(sys, s0ixWarnParam)); err == nil {
		t.Error("LogS0ixFailures created the parameter")
	}
}
