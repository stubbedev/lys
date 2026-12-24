// Package gputest picks the Vulkan driver the GPU tests run on, from
// the environment: LYS_TEST_GPU=lavapipe runs them on Mesa's CPU
// driver (CI, no GPU needed), whose ICD file LYS_TEST_LAVAPIPE names
// (the dev shell sets it); LYS_TEST_GPU=host runs them on the host's
// GPU, and fails when the loader offers only a device on the CPU;
// unset, they run where a device is found and skip elsewhere.
package gputest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/gpu/vkenv"
	"github.com/stubbedev/lys/lib/third_party/vk"
	"github.com/stubbedev/lys/lib/xdg"
)

// Env is what the GPU tests run on: lavapipe, or host.
const Env = "LYS_TEST_GPU"

// mode is the device LYS_TEST_GPU asks the GPU tests to run on.
type mode int

const (
	anyDevice mode = iota
	lavapipe
	host
)

// parseMode reads LYS_TEST_GPU's value.
func parseMode(v string) (mode, error) {
	switch v {
	case "":
		return anyDevice, nil
	case "lavapipe":
		return lavapipe, nil
	case "host":
		return host, nil
	}
	return anyDevice, fmt.Errorf("gputest: LYS_TEST_GPU=%q, want lavapipe or host", v)
}

// Setup points the Vulkan loader, through setenv, at the driver
// LYS_TEST_GPU asks for, and at the validation layer when
// LYS_TEST_VULKAN_LAYERS names the directory of its manifest (the
// dev shell does): any error the layer finds stops the test with a
// SIGTRAP at the offending call, after logging it. required is whether
// a missing device fails the test rather than skipping it. In host
// mode it fails unless the loader offers a device that is not on the
// CPU: a session that points the loader at lavapipe would otherwise
// run every host test on llvmpipe.
func Setup(setenv func(key, value string) error) (required bool, err error) {
	v := os.Getenv(Env)
	m, err := parseMode(v)
	required = v != ""
	if err != nil {
		return required, err
	}
	env := [][2]string{{xdg.CacheHomeEnv, filepath.Join(os.TempDir(), "lys-gputest-cache")}}
	if m == lavapipe {
		icd := os.Getenv("LYS_TEST_LAVAPIPE")
		if icd == "" {
			return required, errors.New(Env + "=lavapipe without LYS_TEST_LAVAPIPE (the dev shell sets it)")
		}
		env = append(env, [2]string{vkenv.DriverFiles, icd})
	}
	if layers := os.Getenv("LYS_TEST_VULKAN_LAYERS"); layers != "" {
		env = append(env,
			[2]string{"VK_ADD_LAYER_PATH", layers},
			[2]string{"VK_LOADER_LAYERS_ENABLE", "*validation"},
			[2]string{"VK_KHRONOS_VALIDATION_DEBUG_ACTION", "VK_DBG_LAYER_ACTION_LOG_MSG,VK_DBG_LAYER_ACTION_BREAK"},
		)
	}
	for _, kv := range env {
		if err := setenv(kv[0], kv[1]); err != nil {
			return required, fmt.Errorf("gputest: setting %s: %w", kv[0], err)
		}
	}
	if m == host {
		return required, hostOffersAGPU()
	}
	return required, nil
}

// SetupTest is Setup for t alone, through t.Setenv.
func SetupTest(t testing.TB) (required bool, err error) {
	return Setup(func(key, value string) error {
		t.Setenv(key, value)
		return nil
	})
}

// Enabled reports whether LYS_TEST_GPU asks for the GPU tests, which
// the suites outside package gpu run only then.
func Enabled() bool { return os.Getenv(Env) != "" }

// device is a Vulkan device the loader enumerates.
type device struct {
	name string
	cpu  bool
}

// probes holds hostOffersAGPU's verdict per environment: each probe
// loads the drivers, and some (NVIDIA's) strand memory each time they
// are loaded again, so a process probes each environment once.
var probes struct {
	mu      sync.Mutex
	verdict map[string]error
}

// hostOffersAGPU fails unless the Vulkan loader, under the process's
// environment, offers a device that is not on the CPU.
func hostOffersAGPU() error {
	environ := os.Environ()
	slices.Sort(environ)
	key := strings.Join(environ, "\x00")
	probes.mu.Lock()
	defer probes.mu.Unlock()
	if err, ok := probes.verdict[key]; ok {
		return err
	}
	devices, err := enumerate()
	if err == nil {
		err = gpuAmong(devices, vkenv.Chosen(os.Getenv))
	}
	if probes.verdict == nil {
		probes.verdict = map[string]error{}
	}
	probes.verdict[key] = err
	return err
}

// gpuAmong fails unless devices, which the loader enumerates under the
// driver choices pins, hold one that is not on the CPU, naming those
// it found and the pins.
func gpuAmong(devices []device, pins []string) error {
	if slices.ContainsFunc(devices, func(d device) bool { return !d.cpu }) {
		return nil
	}
	found := "no device"
	if len(devices) > 0 {
		names := make([]string, len(devices))
		for i, d := range devices {
			names[i] = d.name
		}
		found = "only devices on the CPU: " + strings.Join(names, ", ")
	}
	if len(pins) == 0 {
		return fmt.Errorf("gputest: LYS_TEST_GPU=host, but the Vulkan loader finds %s under %s: this host has no Vulkan driver for its GPU", found, describe(pins))
	}
	return fmt.Errorf("gputest: LYS_TEST_GPU=host, but the Vulkan loader finds %s under %s: run host mode without the variables that point it at a software driver", found, describe(pins))
}

// describe names the driver choices pins, or the loader's default
// search when there are none.
func describe(pins []string) string {
	if len(pins) == 0 {
		return "the loader's default driver search"
	}
	return strings.Join(pins, " ")
}

// enumerate lists the devices a Vulkan instance made under the
// process's environment enumerates, in the loader's order.
func enumerate() ([]device, error) {
	if err := vk.Init(); err != nil {
		return nil, fmt.Errorf("gputest: LYS_TEST_GPU=host without a Vulkan loader: %w", err)
	}
	cmds := vk.NewCommands()
	if err := cmds.LoadGlobal(); err != nil {
		return nil, fmt.Errorf("gputest: LYS_TEST_GPU=host, loading the Vulkan loader's commands: %w", err)
	}
	ici := vk.InstanceCreateInfo{SType: vk.StructureTypeInstanceCreateInfo}
	var instance vk.Instance
	if r := cmds.CreateInstance(&ici, nil, &instance); r != vk.Success {
		return nil, fmt.Errorf("gputest: LYS_TEST_GPU=host, but vkCreateInstance fails (%d) under %s", r, describe(vkenv.Chosen(os.Getenv)))
	}
	if err := cmds.LoadInstance(instance); err != nil {
		cmds.DestroyInstance(instance, nil)
		return nil, fmt.Errorf("gputest: LYS_TEST_GPU=host, loading the Vulkan instance's commands: %w", err)
	}
	defer cmds.DestroyInstance(instance, nil)
	var n uint32
	if r := cmds.EnumeratePhysicalDevices(instance, &n, nil); r != vk.Success {
		return nil, fmt.Errorf("gputest: LYS_TEST_GPU=host, counting the Vulkan devices: vkEnumeratePhysicalDevices %d", r)
	}
	if n == 0 {
		return nil, nil
	}
	phys := make([]vk.PhysicalDevice, n)
	if r := cmds.EnumeratePhysicalDevices(instance, &n, &phys[0]); r != vk.Success {
		return nil, fmt.Errorf("gputest: LYS_TEST_GPU=host, listing the Vulkan devices: vkEnumeratePhysicalDevices %d", r)
	}
	devices := make([]device, 0, n)
	for _, p := range phys[:n] {
		var props vk.PhysicalDeviceProperties
		cmds.GetPhysicalDeviceProperties(p, &props)
		name := props.DeviceName[:]
		if i := slices.Index(name, 0); i >= 0 {
			name = name[:i]
		}
		devices = append(devices, device{name: string(name), cpu: props.DeviceType == vk.PhysicalDeviceTypeCpu})
	}
	return devices, nil
}
