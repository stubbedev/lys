package system

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

type fakeMachine struct {
	cpu     CPU
	memory  Memory
	disks   []Disk
	failure error
}

func (f *fakeMachine) Host(context.Context) (host, error) {
	return host{Name: "desk", Uptime: 26*time.Hour + 3*time.Minute}, f.failure
}
func (f *fakeMachine) CPU(context.Context) (CPU, error)       { return f.cpu, f.failure }
func (f *fakeMachine) Memory(context.Context) (Memory, error) { return f.memory, f.failure }
func (f *fakeMachine) Disks(context.Context) ([]Disk, error)  { return f.disks, f.failure }

func busyMachine() *fakeMachine {
	warm := float32(61.4)
	return &fakeMachine{
		cpu: CPU{
			UsedPercent: 25, AverageFrequencyMHz: 3200, HighestFrequencyMHz: 4500, BusiestFrequencyMHz: 4400,
			TemperatureCelsius: &warm, Cores: []Core{{UsedPercent: 10, FrequencyMHz: 2000}, {UsedPercent: 40, FrequencyMHz: 4400}},
		},
		memory: Memory{
			TotalBytes: 16 << 30, UsedBytes: 12 << 30, AvailableBytes: 4 << 30, UsedPercent: 75,
			SwapTotalBytes: 2 << 30, SwapFreeBytes: 1 << 30, SwapUsedPercent: 50,
		},
		disks: []Disk{
			{MountPoint: "/", Filesystem: "ext4", TotalBytes: 100 << 30, UsedBytes: 95 << 30, AvailableBytes: 5 << 30},
			{MountPoint: "/home", Filesystem: "btrfs", TotalBytes: 200 << 30, UsedBytes: 50 << 30, AvailableBytes: 150 << 30},
		},
	}
}

func run(m *fakeMachine, args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[machine](m)), append([]string{"system"}, args...)...)
}

func TestCommands(t *testing.T) {
	const (
		memory     = "RAM\t75%\t4.0 GiB\t16.0 GiB\nSwap\t50%\t1.0 GiB\t2.0 GiB\n"
		disks      = "/\t95%\t5.0 GiB\t100.0 GiB\text4\n/home\t25%\t150.0 GiB\t200.0 GiB\tbtrfs\n"
		memoryJSON = `{"total_bytes":17179869184,"used_bytes":12884901888,"available_bytes":4294967296,"used_percent":75,"swap_total_bytes":2147483648,"swap_free_bytes":1073741824,"swap_used_percent":50}`
		disksJSON  = `[{"mount_point":"/","filesystem":"ext4","total_bytes":107374182400,"used_bytes":102005473280,"available_bytes":5368709120},{"mount_point":"/home","filesystem":"btrfs","total_bytes":214748364800,"used_bytes":53687091200,"available_bytes":161061273600}]`
	)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"status"}, "Host\tdesk\nUptime\t26h3m0s\n" + memory + disks},
		{[]string{"status", "--json"}, `{"hostname":"desk","uptime_seconds":93780,"memory":` + memoryJSON + `,"disks":` + disksJSON + "}\n"},
		{[]string{"cpu"}, "Used\t25%\nTemperature\t61 °C\nAverage\t3200 MHz\nHighest\t4500 MHz\nBusiest core\t4400 MHz\n0\t10%\t2000 MHz\n1\t40%\t4400 MHz\n"},
		{[]string{"cpu", "--json"}, `{"used_percent":25,"average_frequency_mhz":3200,"highest_frequency_mhz":4500,"busiest_frequency_mhz":4400,"temperature_celsius":61.4,"cores":[{"used_percent":10,"frequency_mhz":2000},{"used_percent":40,"frequency_mhz":4400}]}` + "\n"},
		{[]string{"memory"}, memory},
		{[]string{"memory", "--json"}, memoryJSON + "\n"},
		{[]string{"disks"}, disks},
		{[]string{"disks", "--json"}, disksJSON + "\n"},
	} {
		if got, want := run(busyMachine(), tc.args...), (clitest.Outcome{Out: tc.want}); got != want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, want)
		}
	}
}

func TestWhatAMachineLacksIsLeftOut(t *testing.T) {
	bare := &fakeMachine{cpu: CPU{UsedPercent: 5}, memory: Memory{TotalBytes: 1 << 30, AvailableBytes: 1 << 30}}
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
	}{
		{[]string{"cpu", "--json"}, clitest.Outcome{Out: `{"used_percent":5,"cores":[]}` + "\n"}},
		{[]string{"cpu"}, clitest.Outcome{Out: "Used\t5%\nTemperature\t\nAverage\t\nHighest\t\nBusiest core\t\n"}},
		{[]string{"memory"}, clitest.Outcome{Out: "RAM\t0%\t1.0 GiB\t1.0 GiB\n"}},
		{[]string{"disks"}, clitest.Outcome{Err: "No disks are mounted.\n"}},
	} {
		if got := run(bare, tc.args...); got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, verb := range []string{"status", "cpu", "memory", "disks"} {
		want := clitest.Outcome{Status: 1, Err: "lysctl system " + verb + ": the fake service: no procfs\n"}
		if got := run(&fakeMachine{failure: errors.New("no procfs")}, verb); got != want {
			t.Errorf("%s: got %+v, want %+v", verb, got, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, verb := range []string{"status", "cpu"} {
		got := clitest.Terminal.Run(noun(clitest.Service[machine](busyMachine())), "system", verb)
		clitest.Golden(t, verb+".golden", got.Out)
	}
}
