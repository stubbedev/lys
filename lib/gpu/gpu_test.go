package gpu

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/third_party/vk"
	"github.com/stubbedev/lys/lib/udmabuf"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestMain(m *testing.M) {
	if _, err := gputest.Setup(os.Setenv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// openDevice opens the test's device (TestMain has gputest pick the
// driver), keeping no pipeline cache; with none the test skips, unless
// LYS_TEST_GPU asks for one.
func openDevice(t testing.TB) *Device {
	t.Helper()
	return openDeviceIn(t, noEnv)
}

func noEnv(string) string { return "" }

// openDeviceIn is openDevice keeping its pipeline cache under env's
// cache directory.
func openDeviceIn(t testing.TB, env xdg.Env) *Device {
	t.Helper()
	d, err := Open(env)
	if errors.Is(err, ErrNoVulkan) || errors.Is(err, ErrNoDevice) {
		if gputest.Enabled() {
			t.Fatalf("no GPU device for LYS_TEST_GPU=%s: %v", os.Getenv("LYS_TEST_GPU"), err)
		}
		t.Skipf("no Vulkan device: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	t.Logf("device: %s", d.Name())
	return d
}

// exportingDevice is openDevice for a test of dmabuf targets: it
// skips on a device that renders only offscreen (lavapipe without a
// DRM node, as in CI).
func exportingDevice(t testing.TB) *Device {
	t.Helper()
	d := openDevice(t)
	if !d.Exports() {
		if _, err := d.NewTarget(4, 4, fourcc.ARGB8888, []fourcc.Modifier{0}); !errors.Is(err, ErrNoDmabuf) {
			t.Fatalf("NewTarget on a device without dmabuf export: %v, want ErrNoDmabuf", err)
		}
		t.Skipf("%s does not export dmabufs", d.Name())
	}
	return d
}

// A target's memory is a dmabuf in a modifier the device renders to,
// and what the GPU writes into it reads back.
func TestTargetClearsAndReadsBack(t *testing.T) {
	d := exportingDevice(t)
	mods, err := d.Modifiers(fourcc.ARGB8888)
	if err != nil || len(mods) == 0 {
		t.Fatalf("modifiers %v, %v", mods, err)
	}
	tg, err := d.NewTarget(64, 32, fourcc.ARGB8888, mods)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	buf := tg.Dmabuf()
	if err := buf.Validate(); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range mods {
		found = found || m == buf.Modifier
	}
	if !found || buf.Planes[0].Stride < 64*4 {
		t.Errorf("dmabuf %+v, want one of %v and a stride of at least a row", buf, mods)
	}
	if err := tg.clear([4]float32{0.2, 0.4, 0.6, 1}); err != nil {
		t.Fatal(err)
	}
	img, err := tg.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	if c := img.RGBAAt(40, 20); c.R != 51 || c.G != 102 || c.B != 153 || c.A != 255 {
		t.Errorf("read back %v, want the cleared {51 102 153 255}", c)
	}
}

// A size or format the device cannot target fails at once.
func TestNewTargetRejectsBadRequests(t *testing.T) {
	d := exportingDevice(t)
	mods, _ := d.Modifiers(fourcc.ARGB8888)
	if _, err := d.NewTarget(0, 10, fourcc.ARGB8888, mods); err == nil {
		t.Error("a zero-width target was made")
	}
	if _, err := d.NewTarget(10, 10, fourcc.NV12, mods); err == nil {
		t.Error("an NV12 target was made")
	}
	if _, err := d.NewTarget(10, 10, fourcc.ARGB8888, nil); err == nil {
		t.Error("a target with no modifier was made")
	}
	if _, err := d.NewTarget(d.maxDim+1, 10, fourcc.ARGB8888, mods); err == nil || !strings.Contains(err.Error(), strconv.Itoa(d.maxDim+1)) {
		t.Errorf("a target wider than any modifier exports: %v, want an error naming its size", err)
	}
}

// Closing the device closes its targets, and a target closed after
// its device does nothing.
func TestDeviceCloseClosesTargets(t *testing.T) {
	d := openDevice(t)
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if !tg.closed {
		t.Fatal("the device closed and left its target open")
	}
	tg.Close()
}

// A target takes the consumer's modifiers the device renders in, linear
// among them, and refuses a list with none it can, as an implicit-only
// one, naming both lists; XRGB8888 allocates as ARGB8888 does (#330).
func TestTargetModifiersMeetTheDevices(t *testing.T) {
	d := exportingDevice(t)
	mods, err := d.Modifiers(fourcc.XRGB8888)
	if err != nil || len(mods) == 0 {
		t.Fatalf("modifiers %v, %v", mods, err)
	}
	const unknown fourcc.Modifier = 0x0abc000000000001
	tg, err := d.NewTarget(16, 8, fourcc.XRGB8888, []fourcc.Modifier{unknown, mods[0]})
	if err != nil {
		t.Fatalf("a list holding one supported modifier: %v", err)
	}
	if b := tg.Dmabuf(); b.Modifier != mods[0] || b.Format != fourcc.XRGB8888 || len(b.Planes) != 1 {
		t.Errorf("allocated %s in %s with %d planes, want %s in XRGB8888", b.Modifier, b.Format, len(b.Planes), mods[0])
	}
	tg.Close()
	if slices.Contains(mods, fourcc.Linear) {
		tg, err := d.NewTarget(16, 8, fourcc.ARGB8888, []fourcc.Modifier{fourcc.Linear})
		if err != nil || tg.Dmabuf().Modifier != fourcc.Linear {
			t.Fatalf("linear on offer: %v", err)
		}
		tg.Close()
	}
	if _, err := d.NewTarget(16, 8, fourcc.ARGB8888, []fourcc.Modifier{fourcc.Invalid}); err == nil || !strings.Contains(err.Error(), "none of the modifiers") {
		t.Errorf("an implicit-only list: %v, want an error naming the lists", err)
	}
}

// OpenNode opens the device behind a render node and behind its
// primary node, which a compositor's linux-dmabuf main device may name
// instead, and refuses one no device is; a host without DRM nodes
// (lavapipe alone) skips (#330).
func TestOpenNode(t *testing.T) {
	render, _ := filepath.Glob(drm.RenderNodeGlob)
	primary, _ := filepath.Glob("/dev/dri/card*")
	if _, err := OpenNode(noEnv, 0); err == nil {
		t.Error("device number 0 opened a device")
	}
	opened, present := 0, 0
	var reasons []error
	for _, kind := range []struct {
		name  string
		nodes []string
	}{{"render", render}, {"primary", primary}} {
		if len(kind.nodes) > 0 {
			present++
		}
		for _, n := range kind.nodes {
			var st unix.Stat_t
			if err := unix.Stat(n, &st); err != nil {
				t.Fatal(err)
			}
			d, err := OpenNode(noEnv, st.Rdev)
			if err != nil {
				reasons = append(reasons, err)
				continue
			}
			if !d.Exports() {
				t.Errorf("%s opened %s, which does not export dmabufs", n, d.Name())
			}
			t.Logf("%s node %s: %s", kind.name, n, d.Name())
			d.Close()
			opened++
			break
		}
	}
	switch {
	case opened == 0:
		t.Skipf("no DRM node opens a Vulkan device: %v", errors.Join(reasons...))
	case opened < present:
		t.Errorf("only %d of the %d kinds of DRM node present opens a GPU: %v", opened, present, errors.Join(reasons...))
	}
}

// A Buffer is allocated for transfer and sampling only, so it is
// offered the layouts the device exports but cannot render to (linear
// on NVIDIA) besides the rest; it allocates in an offered one and
// refuses a list with none it can, closing with the device (#335).
func TestBufferExportsWithoutRendering(t *testing.T) {
	d := exportingDevice(t)
	mods, err := d.ExportModifiers(fourcc.XRGB8888)
	if err != nil || len(mods) == 0 {
		t.Fatalf("export modifiers %v, %v", mods, err)
	}
	render, _ := d.Modifiers(fourcc.XRGB8888)
	t.Logf("%s: export %v, render %v", d.Name(), mods, render)
	if strings.Contains(d.Name(), "NVIDIA") && !slices.Contains(mods, fourcc.Linear) {
		t.Errorf("NVIDIA exports no linear XRGB8888 buffer: %v", mods)
	}
	for _, m := range mods {
		b, err := d.NewBuffer(64, 16, fourcc.XRGB8888, []fourcc.Modifier{m})
		if err != nil {
			t.Fatalf("modifier %s: %v", m, err)
		}
		if buf := b.Dmabuf(); buf.Modifier != m || len(buf.Planes) != 1 || buf.Format != fourcc.XRGB8888 || (m == fourcc.Linear && buf.Planes[0].Stride < 64*4) {
			t.Errorf("modifier %s: allocated %+v", m, buf)
		}
		b.Close()
		b.Close()
	}
	if _, err := d.NewBuffer(16, 8, fourcc.XRGB8888, []fourcc.Modifier{fourcc.Invalid}); err == nil || !strings.Contains(err.Error(), "none of the modifiers") {
		t.Errorf("an implicit-only list: %v, want an error naming the lists", err)
	}
	if _, err := d.NewBuffer(16, 8, fourcc.XRGB8888, []fourcc.Modifier{mods[0]}); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if len(d.buffers) != 0 {
		t.Errorf("%d buffers outlived their device", len(d.buffers))
	}
}

// Buffers the CPU reads back (a frame's readbacks, ReadPixels, the
// encoder's bitstream) sit in cached memory where the device has any:
// uncached, write-combined memory reads back some forty times slower
// (418 MB/s against 16 GB/s on an RTX 3060 Ti).
func TestReadBuffersAreCached(t *testing.T) {
	d := openDevice(t)
	cached := vk.MemoryPropertyFlags(vk.MemoryPropertyHostVisibleBit | vk.MemoryPropertyHostCachedBit)
	offered := false
	for i := range d.memProps.MemoryTypeCount {
		offered = offered || d.memProps.MemoryTypes[i].PropertyFlags&cached == cached
	}
	if !offered {
		t.Skipf("%s has no cached host memory", d.Name())
	}
	for _, n := range []int{1, 1 << 20} {
		if err := d.fitReadback(n); err != nil {
			t.Fatal(err)
		}
		if len(d.readback.mapped) < n || d.readback.flags&cached != cached {
			t.Errorf("the readback for %d bytes holds %d in memory %#x, want cached", n, len(d.readback.mapped), d.readback.flags)
		}
	}
}

// exportProofEnv marks the child run of TestExportsIsProven.
const exportProofEnv = "LYS_TEST_EXPORT_PROOF"

// A driver that offers dmabuf export but cannot do it opens as a
// device that does not export, so callers draw offscreen or on the CPU
// instead of failing every frame: lavapipe offers export with
// /dev/udmabuf hidden, then fails every export allocation. The test
// reruns itself on lavapipe in a user namespace without /dev/udmabuf.
func TestExportsIsProven(t *testing.T) {
	if os.Getenv(exportProofEnv) != "" {
		d := openDevice(t)
		if d.Exports() {
			t.Errorf("%s exports with /dev/udmabuf hidden", d.Name())
		}
		if cpu, err := OpenCPU(noEnv); !errors.Is(err, ErrNoDevice) {
			if err == nil {
				cpu.Close()
			}
			t.Errorf("OpenCPU with /dev/udmabuf hidden gives %v, want ErrNoDevice", err)
		}
		return
	}
	lavapipe := os.Getenv("LYS_TEST_LAVAPIPE")
	unshare, err := exec.LookPath("unshare")
	if lavapipe == "" || err != nil {
		t.Skip("needs the dev shell's lavapipe and unshare")
	}
	if _, err := os.Stat(udmabuf.Device); err != nil {
		t.Skip("no /dev/udmabuf to hide")
	}
	cmd := exec.Command(unshare, "-rm", "sh", "-c", `mount --bind /dev/null /dev/udmabuf && exec "$0" -test.run '^TestExportsIsProven$' -test.v`, os.Args[0])
	cmd.Env = append(os.Environ(), exportProofEnv+"=1", "LYS_TEST_GPU=lavapipe")
	out, err := cmd.CombinedOutput()
	if err != nil && strings.Contains(string(out), "unshare:") {
		t.Skipf("no user namespace: %s", strings.TrimSpace(string(out)))
	}
	if err != nil {
		t.Fatalf("the run without /dev/udmabuf: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "--- PASS: TestExportsIsProven") {
		t.Fatalf("the run without /dev/udmabuf did not pass:\n%s", out)
	}
}

// Devices open and close on several goroutines at once, as a shell's
// renderer, its screencasts and its recorder do, while collections run
// throughout: the structures a Vulkan call reads stay alive through
// the call though C sees them only as integers (it crashed in
// vkCreateInstance before).
func TestDevicesOpenConcurrently(t *testing.T) {
	if d, err := Open(noEnv); err != nil {
		t.Skipf("no Vulkan device: %v", err)
	} else {
		d.Close()
	}
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
			}
		}
	}()
	defer close(stop)
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for range 2 {
				d, err := Open(noEnv)
				if err != nil {
					t.Errorf("goroutine %d: %v", g, err)
					return
				}
				d.Close()
			}
		})
	}
	wg.Wait()
}

// Devices come from the process's one Vulkan instance, which outlives
// them: opening and closing again neither makes another instance nor
// reloads the driver, so the device stays the same one (#12).
func TestDevicesShareTheProcessInstance(t *testing.T) {
	first := openDevice(t)
	name, instance := first.Name(), first.instance
	for i := range 2 {
		d, err := Open(noEnv)
		if err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
		if d.instance != instance {
			t.Fatalf("open %d made another instance", i)
		}
		if d.Name() != name {
			t.Fatalf("open %d got %q, want %q", i, d.Name(), name)
		}
		d.Close()
	}
}

// Each set of drivers an open asks for has its own process instance,
// kept as the first one is: one loading only lavapipe beside the one
// loading every driver, so a card's driver loaded first never hides
// lavapipe from a later CPU open (#380).
func TestEachDriverSetHasItsOwnProcessInstance(t *testing.T) {
	cpuDevice, err := OpenCPU(noEnv)
	if errors.Is(err, ErrNoDevice) && os.Getenv("LYS_TEST_GPU") != "lavapipe" {
		t.Skipf("no Vulkan device on the CPU exports dmabufs here: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	cpuDevice.Close()
	every, _, err := processInstance("")
	if err != nil {
		t.Fatal(err)
	}
	cpu, cmds, err := processInstance(cpuManifests)
	if err != nil {
		t.Fatal(err)
	}
	if cpu == every {
		t.Fatalf("the instance for %s is the one loading every driver", cpuManifests)
	}
	if again, _, err := processInstance(cpuManifests); err != nil || again != cpu {
		t.Fatalf("a second open for %s got instance %v (%v), want %v", cpuManifests, again, err, cpu)
	}
	n := physicalDeviceCount(cmds, cpu)
	phys := make([]vk.PhysicalDevice, n)
	cmds.EnumeratePhysicalDevices(cpu, &n, &phys[0])
	for _, p := range phys {
		var props vk.PhysicalDeviceProperties
		cmds.GetPhysicalDeviceProperties(p, &props)
		if props.DeviceType != vk.PhysicalDeviceTypeCpu {
			t.Errorf("the instance for %s enumerates %s, a device of type %d", cpuManifests, cname(props.DeviceName[:]), props.DeviceType)
		}
	}
}

func TestOpenCPUOpensOnlyADeviceOnTheCPU(t *testing.T) {
	d, err := OpenCPU(noEnv)
	if errors.Is(err, ErrNoDevice) && os.Getenv("LYS_TEST_GPU") != "lavapipe" {
		t.Skipf("no Vulkan device on the CPU exports dmabufs here: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var props vk.PhysicalDeviceProperties
	d.cmds.GetPhysicalDeviceProperties(d.phys, &props)
	if props.DeviceType != vk.PhysicalDeviceTypeCpu {
		t.Errorf("OpenCPU opened %s, a device of type %d", d.Name(), props.DeviceType)
	}
	if !d.Exports() {
		t.Errorf("OpenCPU opened %s, which does not export dmabufs", d.Name())
	}
	if _, ok := d.RenderNode(); ok {
		t.Errorf("%s on the CPU names a render node", d.Name())
	}
}

func TestRenderNodeIsTheDevicesOwnNode(t *testing.T) {
	d := openDevice(t)
	path, ok := d.RenderNode()
	if !ok {
		if path != "" {
			t.Errorf("an absent render node came with the path %q", path)
		}
		t.Logf("%s names no render node", d.Name())
		return
	}
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		t.Fatalf("the render node %s: %v", path, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFCHR || st.Rdev != d.renderDev {
		t.Errorf("%s is device %d:%d, the driver names %d:%d", path, unix.Major(st.Rdev), unix.Minor(st.Rdev), unix.Major(d.renderDev), unix.Minor(d.renderDev))
	}
}
