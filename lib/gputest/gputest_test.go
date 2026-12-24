package gputest

import (
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/gpu/vkenv"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestParseModeRefusesAnUnknownDevice(t *testing.T) {
	for v, want := range map[string]mode{"": anyDevice, "lavapipe": lavapipe, "host": host} {
		if got, err := parseMode(v); err != nil || got != want {
			t.Errorf("parseMode(%q) = %v, %v, want %v", v, got, err, want)
		}
	}
	t.Setenv("LYS_TEST_GPU", "nvidia")
	required, err := SetupTest(t)
	if err == nil || err.Error() != `gputest: LYS_TEST_GPU="nvidia", want lavapipe or host` || !required {
		t.Errorf("Setup with LYS_TEST_GPU=nvidia: required %v, %v", required, err)
	}
}

func TestGPUAmongTakesOnlyADeviceOffTheCPU(t *testing.T) {
	llvmpipe := device{name: "llvmpipe (LLVM 21.1.8, 256 bits)", cpu: true}
	nvidia := device{name: "NVIDIA GeForce RTX 3060 Ti"}
	pins := []string{vkenv.DriverFiles + "=/mesa/lvp_icd.x86_64.json"}
	tests := []struct {
		name    string
		devices []device
		pins    []string
		want    string
	}{
		{"a GPU before lavapipe", []device{nvidia, llvmpipe}, nil, ""},
		{"a GPU under a pin", []device{nvidia}, pins, ""},
		{"lavapipe pinned", []device{llvmpipe}, pins, "gputest: LYS_TEST_GPU=host, but the Vulkan loader finds only devices on the CPU: llvmpipe (LLVM 21.1.8, 256 bits) under VK_DRIVER_FILES=/mesa/lvp_icd.x86_64.json: run host mode without the variables that point it at a software driver"},
		{"lavapipe alone", []device{llvmpipe}, nil, "gputest: LYS_TEST_GPU=host, but the Vulkan loader finds only devices on the CPU: llvmpipe (LLVM 21.1.8, 256 bits) under the loader's default driver search: this host has no Vulkan driver for its GPU"},
		{"nothing", nil, pins, "gputest: LYS_TEST_GPU=host, but the Vulkan loader finds no device under VK_DRIVER_FILES=/mesa/lvp_icd.x86_64.json: run host mode without the variables that point it at a software driver"},
	}
	for _, tt := range tests {
		err := gpuAmong(tt.devices, tt.pins)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// A session that points the loader at lavapipe alone (the dev shell's
// VK_DRIVER_FILES) fails host mode, naming the CPU device and the pin,
// rather than running the host tests on llvmpipe (#578).
func TestHostModeFailsWhenTheLoaderIsPinnedToLavapipe(t *testing.T) {
	icd := os.Getenv("LYS_TEST_LAVAPIPE")
	if icd == "" {
		t.Skip("LYS_TEST_LAVAPIPE is unset (the dev shell sets it)")
	}
	t.Setenv("LYS_TEST_GPU", "host")
	t.Setenv(vkenv.DriverFiles, icd)
	required, err := SetupTest(t)
	if !required || err == nil {
		t.Fatalf("host mode pinned to %s: required %v, %v, want a failure", icd, required, err)
	}
	for _, want := range []string{"only devices on the CPU: llvmpipe", vkenv.DriverFiles + "=" + icd, "run host mode without"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("host mode pinned to lavapipe: %v, want it to say %q", err, want)
		}
	}
}

// Host mode, where Setup lets it run, opens a device that is not on
// the CPU.
func TestHostModeOpensADeviceOffTheCPU(t *testing.T) {
	if os.Getenv("LYS_TEST_GPU") != "host" {
		t.Skip("LYS_TEST_GPU is not host")
	}
	if _, err := SetupTest(t); err != nil {
		t.Fatal(err)
	}
	devices, err := enumerate()
	if err != nil {
		t.Fatal(err)
	}
	d, err := gpu.Open(xdg.OS)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, dev := range devices {
		if dev.name == d.Name() && !dev.cpu {
			t.Logf("host mode opened %s", d.Name())
			return
		}
	}
	t.Errorf("host mode opened %s, not a GPU among %v", d.Name(), devices)
}

// Within holds two colors whose channels each differ by up to the
// tolerance, and not two where one channel differs by more.
func TestWithinBoundsEachChannel(t *testing.T) {
	a := color.RGBA{R: 75, G: 38, B: 0, A: 96}
	if !Within(a, color.RGBA{R: 76, G: 37, B: 1, A: 95}, AxisSampleDiff) {
		t.Errorf("colors 1 apart in every channel are not within %d", AxisSampleDiff)
	}
	for i := range 4 {
		b := [4]uint8{a.R, a.G, a.B, a.A}
		b[i] += AxisSampleDiff + 1
		if Within(a, color.RGBA{R: b[0], G: b[1], B: b[2], A: b[3]}, AxisSampleDiff) {
			t.Errorf("colors %d apart in channel %d are within %d", AxisSampleDiff+1, i, AxisSampleDiff)
		}
	}
}
