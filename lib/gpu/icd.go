package gpu

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/gpu/vkenv"
)

// driverManifests are the manifests of the Vulkan drivers that drive a
// DRM node of a kernel driver, as vkenv.DriversSelect globs; "" for a driver
// it knows none for, which loads them all.
func driverManifests(driver string) string {
	switch driver {
	case "i915", "xe":
		return "intel_*"
	case "amdgpu", "radeon":
		return "radeon_*,amd_*"
	case "nouveau":
		return "nouveau_*"
	case "nvidia":
		return "nvidia_*"
	case "virtio_gpu":
		return "virtio_*"
	case "msm":
		return "freedreno_*"
	case "panfrost", "panthor":
		return "panfrost_*"
	case "v3d":
		return "broadcom_*"
	case "asahi":
		return "asahi_*"
	case "powervr":
		return "powervr_*"
	}
	return ""
}

// sysDevChar is where sysfs links a character device number to its
// device.
const sysDevChar = "/sys/dev/char"

// kernelDriver names the kernel driver behind node, read from sysfs
// under root.
func kernelDriver(root string, node drmNode) (string, error) {
	link, err := os.Readlink(filepath.Join(root, fmt.Sprintf("%d:%d", node.major, node.minor), "device", "driver"))
	if err != nil {
		return "", fmt.Errorf("gpu: the kernel driver of DRM node %d:%d: %w", node.major, node.minor, err)
	}
	return filepath.Base(link), nil
}

// cpuManifests are the manifests of the Vulkan drivers that run on the
// CPU, as a vkenv.DriversSelect glob: lavapipe's.
const cpuManifests = "lvp_*"

// driverGlob is the vkenv.DriversSelect value that loads only the Vulkan
// drivers sel can open, "" to load them all: neither a node nor the
// CPU named, a choice already in the environment, or a node whose
// kernel driver is not mapped.
func driverGlob(root string, sel selection, getenv func(string) string) string {
	if !sel.named() {
		return ""
	}
	if len(vkenv.Chosen(getenv)) > 0 {
		return ""
	}
	if sel.cpu {
		return cpuManifests
	}
	driver, err := kernelDriver(root, *sel.node)
	if err != nil {
		debug.Log("gpu", "loading every Vulkan driver: %v", err)
		return ""
	}
	return driverManifests(driver)
}

// selectDrivers limits the loader to glob's drivers while create
// runs, the instance creation: the loader reads the variable then, and
// children the process starts later must not inherit it.
func selectDrivers(glob string, create func() error) error {
	if glob == "" {
		return create()
	}
	if err := os.Setenv(vkenv.DriversSelect, glob); err != nil {
		return fmt.Errorf("gpu: set %s=%s: %w", vkenv.DriversSelect, glob, err)
	}
	defer os.Unsetenv(vkenv.DriversSelect) //nolint:errcheck // Unsetenv fails only on a key with '=' or NUL
	return create()
}
