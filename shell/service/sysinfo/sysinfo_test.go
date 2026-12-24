package sysinfo

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
)

// fakeProc writes a minimal procfs tree and returns its root.
func fakeProc(t *testing.T, stat, meminfo string) string {
	t.Helper()
	dir := t.TempDir()
	if stat != "" {
		if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if meminfo != "" {
		if err := os.WriteFile(filepath.Join(dir, "meminfo"), []byte(meminfo), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// readStat parses the kernel's /proc/stat cpu lines once.
func readStat(k Kernel) (CPUStat, error) {
	file := keptFile{path: filepath.Join(k.proc, "stat")}
	defer file.Close()
	return readCPUStat(&file, nil)
}

// readMemory parses the kernel's meminfo totals once.
func readMemory(k Kernel) (Memory, error) {
	r := k.MemoryReader()
	defer r.Close()
	return r.Read()
}

// cpuTemperature is the reading of the sensor k's lookup settles on.
func cpuTemperature(k Kernel, sensor string) (float32, bool) {
	_, temp, ok := k.findSensor(sensor)
	return temp, ok
}

// procOnly is the kernel of a fake procfs tree over an empty sysfs.
func procOnly(t *testing.T, stat, meminfo string) Kernel {
	t.Helper()
	return Mounted(fakeProc(t, stat, meminfo), t.TempDir())
}

// The reduction: guest leaves user (and guest_nice
// leaves nice), work is user+nice+system+irq+softirq, and the total adds
// idle, iowait, steal, and the guest time once.
func TestReadCPUStatTakesGuestOutOfUserAndNice(t *testing.T) {
	k := procOnly(t, "cpu  100 20 200 1000 50 7 3 9 40 10\ncpu0 60 0 100 500 0 0 0 0 0 0\ncpu1 40 0 100 500 0 0 0 0 0\nintr 1\n", "")
	stat, err := readStat(k)
	if err != nil {
		t.Fatal(err)
	}
	// work = (100-40) + (20-10) + 200 + 7 + 3 = 280
	// total = 280 + 1000 + 50 + 40 + 10 + 9 = 1389
	if stat.Global != (CPUTimes{Work: 280, Total: 1389}) {
		t.Errorf("global = %+v, want work 280 total 1389", stat.Global)
	}
	if len(stat.Cores) != 2 || stat.Cores[1] != (CPUTimes{Work: 140, Total: 640}) {
		t.Errorf("cores = %+v", stat.Cores)
	}
}

func TestReadCPUStatErrors(t *testing.T) {
	k := procOnly(t, "", "")
	if _, err := readStat(k); err == nil {
		t.Error("missing stat file: want an error")
	}
	k = procOnly(t, "intr 123\n", "")
	if _, err := readStat(k); err == nil {
		t.Error("no cpu line: want an error")
	}
	k = procOnly(t, "cpu  1 x\n", "")
	if _, err := readStat(k); err == nil {
		t.Error("a non-numeric field: want an error")
	}
	// Missing trailing fields read as zero, as sysinfo does.
	k = procOnly(t, "cpu  1 2\n", "")
	if stat, err := readStat(k); err != nil || stat.Global != (CPUTimes{Work: 3, Total: 3}) {
		t.Errorf("short line = %+v, %v", stat.Global, err)
	}
}

func TestUsageBetweenReadings(t *testing.T) {
	if got := Usage(CPUTimes{Work: 100, Total: 1000}, CPUTimes{Work: 190, Total: 1100}); got != 90 {
		t.Errorf("usage = %v, want 90", got)
	}
	// Against zero (the first refresh) it is the since-boot average.
	if got := Usage(CPUTimes{}, CPUTimes{Work: 25, Total: 100}); got != 25 {
		t.Errorf("first usage = %v, want 25", got)
	}
	// No elapsed time is no usage, and it never exceeds 100.
	if got := Usage(CPUTimes{Work: 5, Total: 5}, CPUTimes{Work: 5, Total: 5}); got != 0 {
		t.Errorf("idle interval = %v", got)
	}
	if got := Usage(CPUTimes{Work: 0, Total: 10}, CPUTimes{Work: 50, Total: 10}); got != 100 {
		t.Errorf("capped = %v", got)
	}
}

// fakeSys writes files under a fake sysfs root and returns it.
func fakeSys(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// sysOnly is the kernel of a fake sysfs tree over an empty procfs.
func sysOnly(t *testing.T, files map[string]string) Kernel {
	t.Helper()
	return Mounted(t.TempDir(), fakeSys(t, files))
}

// A core's frequency is its cpufreq reading, and a core without one
// reads the first MHz line of /proc/cpuinfo, else 0.
func TestCoreFrequencyFromCpufreqThenCpuinfo(t *testing.T) {
	k := Mounted(fakeProc(t, "cpu  1 0 1 10 0 0 0 0 0 0\ncpu0 1 0 1 10 0 0 0 0 0 0\ncpu1 1 0 1 10 0 0 0 0 0 0\n", ""),
		fakeSys(t, map[string]string{"devices/system/cpu/cpu0/cpufreq/scaling_cur_freq": "3400123\n"}))
	if err := os.WriteFile(filepath.Join(k.proc, "cpuinfo"), []byte("processor\t: 0\ncpu MHz\t\t: 1999.7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := k.CPUReader(CPUConfig{OmitTemperature: true})
	defer r.Close()
	cpu, err := r.Read()
	if err != nil || len(cpu.Cores) != 2 {
		t.Fatalf("read %+v, %v", cpu, err)
	}
	if got := cpu.Cores[0].FrequencyMHz; got != 3400 {
		t.Errorf("cpufreq = %d, want 3400", got)
	}
	if got := cpu.Cores[1].FrequencyMHz; got != 1999 {
		t.Errorf("cpuinfo = %d, want 1999", got)
	}
	if err := os.Remove(filepath.Join(k.proc, "cpuinfo")); err != nil {
		t.Fatal(err)
	}
	if got := k.cpuinfoMHz(); got != 0 {
		t.Errorf("no source = %d, want 0", got)
	}
}

// /proc/stat's cpu lines parse into the global and per-core counters,
// lines without the cpu prefix are skipped, and a counter that is no
// number is an error naming its field.
func TestReadCPUStatParsesTheCPULines(t *testing.T) {
	k := procOnly(t, "cpu  10 1 10 80 2 0 0 0 0 0\ncpu0 4 0 6 40 0 0 0 0\nintr 123 4 5\ncpu1 6 1 4 40 2 0 0 0 0 0\nctxt 99\n", "")
	stat, err := readStat(k)
	if err != nil {
		t.Fatal(err)
	}
	want := CPUStat{Global: CPUTimes{Work: 21, Total: 103}, Cores: []CPUTimes{{Work: 10, Total: 50}, {Work: 11, Total: 53}}}
	if stat.Global != want.Global || !slices.Equal(stat.Cores, want.Cores) {
		t.Errorf("stat = %+v, want %+v", stat, want)
	}
	k = procOnly(t, "cpu  10 x 10 80\n", "")
	if _, err := readStat(k); err == nil || !strings.Contains(err.Error(), "field 1") {
		t.Errorf("a non-numeric counter: %v, want an error naming field 1", err)
	}
	k = procOnly(t, "intr 1\n", "")
	if _, err := readStat(k); err == nil {
		t.Error("a stat without a cpu line parsed")
	}
}

// A sysfs attribute reads trimmed, a long one whole, and a missing one
// reports false.
func TestReadLineOK(t *testing.T) {
	dir := t.TempDir()
	short, long := filepath.Join(dir, "short"), filepath.Join(dir, "long")
	longText := strings.Repeat("model-", 60)
	for path, text := range map[string]string{short: "coretemp\n", long: longText + " \n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok := readLineOK(short); !ok || got != "coretemp" {
		t.Errorf("short = %q %v", got, ok)
	}
	if got, ok := readLineOK(long); !ok || got != longText {
		t.Errorf("long = %d bytes %v, want %d", len(got), ok, len(longText))
	}
	if _, ok := readLineOK(filepath.Join(dir, "missing")); ok {
		t.Error("a missing attribute read")
	}
}

func TestSensorsLabelLikeSysinfoAndAutoPicksByPattern(t *testing.T) {
	k := sysOnly(t, map[string]string{
		hwmonClassDir + "/hwmon0/name":        "nvme\n",
		hwmonClassDir + "/hwmon0/temp1_input": "41850\n",
		hwmonClassDir + "/hwmon1/name":        "k10temp\n",
		hwmonClassDir + "/hwmon1/temp1_input": "55125\n",
		hwmonClassDir + "/hwmon1/temp1_label": "Tctl\n",
		hwmonClassDir + "/hwmon1/temp3_input": "50000\n",
		hwmonClassDir + "/hwmon1/temp3_label": "Tccd1\n",
		hwmonClassDir + "/hwmon2/name":        "acpitz\n",
		hwmonClassDir + "/hwmon2/temp2_label": "orphan\n",
	})
	inputs := k.sensorInputs()
	labels := make([]string, len(inputs))
	for i, in := range inputs {
		labels[i] = in.label
	}
	// A labeled input keeps its label; an unlabeled one is "<chip>
	// tempN"; a label without an input is no sensor.
	if strings.Join(labels, ",") != "nvme temp1,Tctl,Tccd1" {
		t.Fatalf("labels = %v", labels)
	}
	if temp, ok := cpuTemperature(k, "auto"); !ok || temp != 55.125 {
		t.Errorf("auto = %v %v, want Tctl's 55.125", temp, ok)
	}
	if temp, ok := cpuTemperature(k, "tccd"); !ok || temp != 50 {
		t.Errorf("named = %v %v, want 50", temp, ok)
	}
	if _, ok := cpuTemperature(k, "nonexistent"); ok {
		t.Error("an unknown sensor matched")
	}
}

// The lookup reads only the input it settles on: an unmatched sensor's
// input, here a FIFO no one writes, which blocks whoever opens it as a
// device busy answering would stall, is never opened. An input that
// does not read is skipped for the next of its label, and with no hwmon
// sensor read thermal_zone0 answers the unlabeled lookup.
func TestCPUTemperatureReadsOnlyTheMatchedInput(t *testing.T) {
	k := sysOnly(t, map[string]string{
		hwmonClassDir + "/hwmon0/name":        "nvme\n",
		hwmonClassDir + "/hwmon1/name":        "coretemp\n",
		hwmonClassDir + "/hwmon1/temp1_label": "Package id 0\n",
		hwmonClassDir + "/hwmon1/temp1_input": "garbage\n",
		hwmonClassDir + "/hwmon1/temp2_label": "Package id 0\n",
		hwmonClassDir + "/hwmon1/temp2_input": "61000\n",
	})
	fifo := filepath.Join(k.sys, hwmonClassDir+"/hwmon0/temp1_input")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if f, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close()
		}
	})
	type result struct {
		temp float32
		ok   bool
	}
	got := make(chan result, 1)
	go func() {
		temp, ok := cpuTemperature(k, "auto")
		got <- result{temp, ok}
	}()
	if r := waittest.For(t, got, "the lookup to skip the unmatched nvme input"); !r.ok || r.temp != 61 {
		t.Errorf("auto = %v %v, want the second Package id 0 input's 61", r.temp, r.ok)
	}

	k = sysOnly(t, map[string]string{
		hwmonClassDir + "/hwmon0/name":          "nvme\n",
		hwmonClassDir + "/hwmon0/temp1_input":   "unreadable\n",
		thermalClassDir + "/thermal_zone0/temp": "45000\n",
	})
	if temp, ok := cpuTemperature(k, ""); !ok || temp != 45 {
		t.Errorf("unlabeled lookup without a hwmon sensor = %v %v, want thermal_zone0's 45", temp, ok)
	}
	if _, ok := cpuTemperature(k, "auto"); ok {
		t.Error("auto matched thermal_zone0, which carries no label")
	}
}

func TestMeasureCPUIsAboutTheTimeItWaited(t *testing.T) {
	k := procOnly(t, "cpu  100 0 0 0 0 0 0 0 0 0\n", "")
	cpu, err := k.MeasureCPU(CPUConfig{}, func() error {
		return os.WriteFile(filepath.Join(k.proc, "stat"), []byte("cpu  125 0 0 75 0 0 0 0 0 0\n"), 0o600)
	})
	if err != nil || cpu.UsagePercent != 25 {
		t.Errorf("got %v%%, %v; want 25%%", cpu.UsagePercent, err)
	}
}

func TestCPUNowEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := procOnly(t, "cpu  1 0 0 0 0 0 0 0 0 0\n", "").CPUNow(ctx, CPUConfig{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want %v", err, context.Canceled)
	}
}

func TestCPUReaderFirstReadIsSinceBoot(t *testing.T) {
	k := Mounted(fakeProc(t, "cpu  10 0 10 80 0 0 0 0 0 0\ncpu0 10 0 10 80 0 0 0 0 0 0\ncpu1 0 0 0 100 0 0 0 0 0 0\n", ""), fakeSys(t, nil))
	r := k.CPUReader(CPUConfig{Sensor: "auto"})
	cpu, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	if cpu.UsagePercent != 20 || len(cpu.Cores) != 2 || cpu.Cores[0].UsagePercent != 20 || cpu.HasTemperature {
		t.Errorf("first read = %+v", cpu)
	}
	if err := os.WriteFile(filepath.Join(k.proc, "stat"), []byte("cpu  60 0 10 80 0 0 0 0 0 0\ncpu0 10 0 10 80 0 0 0 0 0 0\ncpu1 50 0 0 100 0 0 0 0 0 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cpu, err = r.Read()
	if err != nil {
		t.Fatal(err)
	}
	if cpu.UsagePercent != 100 || cpu.Cores[1].UsagePercent != 100 || cpu.Cores[0].UsagePercent != 0 {
		t.Errorf("second read = %+v", cpu)
	}
}

func TestAggregateStorage(t *testing.T) {
	disks := []Disk{
		{MountPoint: "/", Filesystem: "ext4", TotalBytes: 100, AvailableBytes: 40, UsedBytes: 60},
		{MountPoint: "/home", Filesystem: "btrfs", TotalBytes: 300, AvailableBytes: 100, UsedBytes: 200},
	}
	one, ok := AggregateStorage(disks, []string{"/"})
	if !ok || math.Abs(float64(one.UsagePercent)-60) > 1e-4 || one.Filesystem != "ext4" || one.Multiple {
		t.Errorf("one = %+v %v", one, ok)
	}
	both, ok := AggregateStorage(disks, []string{"/", "/home/", "/nope"})
	if !ok || both.TotalBytes != 400 || both.UsedBytes != 260 || !both.Multiple || math.Abs(float64(both.UsagePercent)-65) > 1e-4 {
		t.Errorf("both = %+v %v", both, ok)
	}
	// A path that is not itself a mount point matches nothing (no
	// statfs of whatever contains it).
	if _, ok := AggregateStorage(disks, []string{"/home/user"}); ok {
		t.Error("a non-mount path matched")
	}
	if _, ok := AggregateStorage(disks, nil); ok {
		t.Error("no paths matched")
	}
}

func TestDisksSkipPseudoFilesystems(t *testing.T) {
	k := Mounted(fakeProc(t, "", ""), t.TempDir())
	k.statfs = func(path string) (uint64, uint64, bool) { return 1000, 250, path != "/mnt/empty" }
	mounts := "/dev/nvme0n1p2 / ext4 rw 0 0\nproc /proc proc rw 0 0\ntmpfs /tmp tmpfs rw 0 0\n" +
		"/dev/sda1 /run/user/1000/x ext4 rw 0 0\n/dev/sdb1 /run/media/usb vfat rw 0 0\n/dev/sdc1 /mnt/my\\040disk xfs rw 0 0\n/dev/sdd1 /mnt/tag\\043one btrfs rw 0 0\n/dev/nvme0n1p2 / ext4 rw 0 0\n"
	if err := os.WriteFile(filepath.Join(k.proc, "mounts"), []byte(mounts), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range k.Disks() {
		got = append(got, d.MountPoint+":"+d.Filesystem)
		if d.UsedBytes != 750 {
			t.Errorf("%s used = %d, want total-available", d.MountPoint, d.UsedBytes)
		}
	}
	if strings.Join(got, ",") != "/:ext4,/run/media/usb:vfat,/mnt/my disk:xfs,/mnt/tag#one:btrfs" {
		t.Errorf("disks = %v", got)
	}
}

func TestReadMemory(t *testing.T) {
	k := procOnly(t, "", "MemTotal:       16000000 kB\nMemAvailable:    8000000 kB\nSwapTotal:       4000000 kB\nSwapFree:        1000000 kB\n")
	mem, err := readMemory(k)
	if err != nil {
		t.Fatalf("ReadMemory: %v", err)
	}
	if mem.Total != 16000000*1024 || mem.Available != 8000000*1024 {
		t.Errorf("mem = %+v", mem)
	}
	if mem.UsagePercent() < 49.9 || mem.UsagePercent() > 50.1 {
		t.Errorf("usage = %f, want 50", mem.UsagePercent())
	}
	if mem.SwapPercent() < 74.9 || mem.SwapPercent() > 75.1 {
		t.Errorf("swap = %f, want 75", mem.SwapPercent())
	}
	// sysinfo's used = total - available.
	if mem.Used() != mem.Total-mem.Available {
		t.Errorf("used = %d", mem.Used())
	}
}

func TestReadMemoryErrors(t *testing.T) {
	k := procOnly(t, "", "")
	if _, err := readMemory(k); err == nil {
		t.Error("missing meminfo: want an error")
	}
	k = procOnly(t, "", "MemTotal: 100 kB\n")
	if _, err := readMemory(k); err == nil {
		t.Error("missing keys: want an error")
	}
	// A zero-total memory reads as 0%, not NaN.
	if got := (Memory{}).UsagePercent(); got != 0 {
		t.Errorf("empty memory usage = %f, want 0", got)
	}
}

func TestGiB(t *testing.T) {
	const gib = 1024 * 1024 * 1024
	if got := GiB(gib / 2); got != "0.5" {
		t.Errorf("GiB = %q, want 0.5", got)
	}
	if got := GiB(3 * gib); got != "3.0" {
		t.Errorf("GiB = %q, want 3.0", got)
	}
}

func TestCPUReaderKeepsItsSensorWhileItReads(t *testing.T) {
	k := Mounted(fakeProc(t, "cpu 1 0 0 0\n", ""), fakeSys(t, map[string]string{
		hwmonClassDir + "/hwmon0/name":        "coretemp\n",
		hwmonClassDir + "/hwmon0/temp1_label": "Package id 0\n",
		hwmonClassDir + "/hwmon0/temp1_input": "40000\n",
	}))
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(k.sys, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := k.CPUReader(CPUConfig{Sensor: "auto"})
	read := func() (float32, bool) {
		t.Helper()
		cpu, err := r.Read()
		if err != nil {
			t.Fatal(err)
		}
		return cpu.TemperatureC, cpu.HasTemperature
	}
	if temp, ok := read(); !ok || temp != 40 {
		t.Fatalf("first read = %v %v", temp, ok)
	}
	write(hwmonClassDir+"/hwmon1/name", "k10temp\n")
	write(hwmonClassDir+"/hwmon1/temp1_label", "Tctl\n")
	write(hwmonClassDir+"/hwmon1/temp1_input", "70000\n")
	write(hwmonClassDir+"/hwmon0/temp1_input", "41000\n")
	if temp, ok := read(); !ok || temp != 41 {
		t.Errorf("second read = %v %v, want the sensor already found, updated, with no rescan", temp, ok)
	}
	if err := os.Remove(filepath.Join(k.sys, hwmonClassDir+"/hwmon0/temp1_input")); err != nil {
		t.Fatal(err)
	}
	if temp, ok := read(); !ok || temp != 70 {
		t.Errorf("after the sensor went away = %v %v, want a rescan to find Tctl's 70", temp, ok)
	}
}

func TestCPUReaderLooksAgainUntilASensorAppears(t *testing.T) {
	k := Mounted(fakeProc(t, "cpu 1 0 0 0\n", ""), fakeSys(t, map[string]string{hwmonClassDir + "/hwmon0/name": "nvme\n"}))
	r := k.CPUReader(CPUConfig{Sensor: "auto"})
	cpu, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	if cpu.HasTemperature {
		t.Fatalf("no sensor reads %v", cpu.TemperatureC)
	}
	dir := filepath.Join(k.sys, hwmonClassDir+"/hwmon1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"name": "coretemp\n", "temp1_label": "Package id 0\n", "temp1_input": "52000\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if cpu, err = r.Read(); err != nil || !cpu.HasTemperature || cpu.TemperatureC != 52 {
		t.Errorf("after the sensor appeared = %+v, %v", cpu, err)
	}
}

func TestCPUReaderReusesItsCoreStorage(t *testing.T) {
	k := Mounted(fakeProc(t, "cpu 1 0 0 0\ncpu0 1 0 0 0\ncpu1 2 0 0 0\n", ""), fakeSys(t, map[string]string{}))
	r := k.CPUReader(CPUConfig{Sensor: "auto"})
	for range 2 {
		if _, err := r.Read(); err != nil {
			t.Fatal(err)
		}
	}
	first := r.prev.Cores
	if _, err := r.Read(); err != nil {
		t.Fatal(err)
	}
	if &r.spare[0] != &first[0] {
		t.Error("the previous counters' storage is not kept for the next read")
	}
	if got := r.prev.Cores; got[0].Work != 1 || got[1].Work != 2 {
		t.Errorf("cores = %+v", got)
	}
}

func TestReadMemoryNamesWhatIsWrong(t *testing.T) {
	k := procOnly(t, "", "MemTotal: 100 kB\nMemAvailable: 50 kB\nSwapFree: 1 kB\n")
	if _, err := readMemory(k); err == nil || !strings.Contains(err.Error(), "misses SwapTotal") {
		t.Errorf("missing line: %v", err)
	}
	k = procOnly(t, "", "MemTotal: lots kB\n")
	if _, err := readMemory(k); err == nil || !strings.Contains(err.Error(), "MemTotal") {
		t.Errorf("bad number: %v", err)
	}
	k = procOnly(t, "", "MemTotalish: 1 kB\nMemTotal:\nMemAvailable: 2 kB\nSwapTotal: 3 kB\nSwapFree: 4 kB\n")
	if _, err := readMemory(k); err == nil || !strings.Contains(err.Error(), "misses MemTotal") {
		t.Errorf("a line with no value, or a longer name, counted as MemTotal: %v", err)
	}
}

func TestReadUint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "attr")
	for _, tc := range []struct {
		body string
		want uint64
		ok   bool
	}{
		{"3400000\n", 3400000, true},
		{"", 0, false},
		{"  \n", 0, false},
		{"12a\n", 0, false},
		{"-1\n", 0, false},
	} {
		if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		attr := keptAttr{path: path}
		got, err := attr.readUint()
		attr.Close()
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("readUint(%q) = %d, %v", tc.body, got, err)
		}
	}
	if _, err := (&keptAttr{path: path + ".missing"}).readUint(); err == nil {
		t.Error("missing attribute: want an error")
	}
}

func TestKeptFileSeesNewContentAndGrowsPastItsBuffer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proc")
	if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	k := keptFile{path: path}
	defer k.Close()
	if got, err := k.read(nil); err != nil || string(got) != "one\n" {
		t.Fatalf("read = %q, %v", got, err)
	}
	long := strings.Repeat("x", 3*keptFileStart)
	if err := os.WriteFile(path, []byte(long), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := k.read(nil); err != nil || string(got) != long {
		t.Fatalf("a file past the buffer read %d bytes, %v", len(got), err)
	}
}

func TestKeptFileStopsOnlyWithTheWholeLineItWasToldToReach(t *testing.T) {
	if holdsLine([]byte("a\nmark: 12"), []byte("mark:")) {
		t.Error("a cut line counted as whole")
	}
	if !holdsLine([]byte("a\nmark: 12\nb"), []byte("mark:")) {
		t.Error("a whole line was missed")
	}
	if holdsLine([]byte("a\nb\n"), []byte("mark:")) {
		t.Error("an absent line was found")
	}
}

func TestKeptFileReopensAfterAFailureAndReportsAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proc")
	k := keptFile{path: path}
	if _, err := k.read(nil); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.WriteFile(path, []byte("now\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if got, err := k.read(nil); err != nil || string(got) != "now\n" {
		t.Fatalf("after it appeared: %q, %v", got, err)
	}
	_ = k.file.Close()
	if _, err := k.read(nil); err == nil {
		t.Fatal("a closed descriptor read")
	}
	if k.file != nil {
		t.Fatal("a failed read kept its descriptor")
	}
	if got, err := k.read(nil); err != nil || string(got) != "now\n" {
		t.Fatalf("after a failure: %q, %v", got, err)
	}
}

func TestCPUReaderOmitsWhatItIsToldTo(t *testing.T) {
	k := procOnly(t, "cpu  1 0 1 8 0 0 0 0 0 0\ncpu0 1 0 1 8 0 0 0 0 0 0\nintr 1\n", "")
	r := k.CPUReader(CPUConfig{OmitFrequency: true, OmitTemperature: true})
	defer r.Close()
	cpu, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	if cpu.UsagePercent == 0 || len(cpu.Cores) != 1 {
		t.Fatalf("usage still has to come through: %+v", cpu)
	}
	if cpu.AvgFrequencyMHz != 0 || cpu.Cores[0].FrequencyMHz != 0 || cpu.HasTemperature {
		t.Errorf("omitted fields were read: %+v", cpu)
	}
}

func TestDisksAtStatsOnlyTheMountsAskedFor(t *testing.T) {
	k := Linux()
	all := k.Disks()
	if len(all) == 0 {
		t.Skip("no real mounts visible")
	}
	want := all[0].MountPoint
	got := k.DisksAt([]string{want + "/"})
	if want == "/" {
		got = k.DisksAt([]string{"/"})
	}
	if len(got) != 1 || got[0].MountPoint != want {
		t.Fatalf("k.DisksAt(%q) = %+v", want, got)
	}
	if got := k.DisksAt([]string{"/no/such/mount"}); len(got) != 0 {
		t.Errorf("a path that is no mount found %+v", got)
	}
	if got := k.DisksAt(nil); len(got) != 0 {
		t.Errorf("no paths found %+v", got)
	}
}

// The reader keeps each core's cpufreq attribute open between polls and
// reads it from its start again, so a poll sees the frequency of that
// moment; Close lets it go, and the next poll opens it anew.
func TestAKeptFrequencyIsReadAfreshEveryPoll(t *testing.T) {
	attr := "devices/system/cpu/cpu0/cpufreq/scaling_cur_freq"
	k := Mounted(fakeProc(t, "cpu  1 0 1 10 0 0 0 0 0 0\ncpu0 1 0 1 10 0 0 0 0 0 0\n", ""), fakeSys(t, map[string]string{attr: "1200000\n"}))
	r := k.CPUReader(CPUConfig{OmitTemperature: true})
	defer r.Close()
	read := func() uint64 {
		t.Helper()
		cpu, err := r.Read()
		if err != nil || len(cpu.Cores) != 1 {
			t.Fatalf("read %+v, %v", cpu, err)
		}
		return cpu.Cores[0].FrequencyMHz
	}
	write := func(khz string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(k.sys, attr), []byte(khz), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := read(); got != 1200 {
		t.Fatalf("first poll %d MHz, want 1200", got)
	}
	write("3600000\n")
	if got := read(); got != 3600 {
		t.Errorf("after the frequency rose, %d MHz, want 3600", got)
	}
	r.Close()
	write("800000\n")
	if got := read(); got != 800 {
		t.Errorf("after Close, %d MHz, want 800 from the reopened attribute", got)
	}
}
