// Package kernfs names the file trees the kernel makes up and the files
// in them that several components read, once for whoever opens them and
// for the tests that put a tree of their own in their place.
package kernfs

// The trees, where every Linux system mounts them.
const (
	Proc = "/proc"
	Sys  = "/sys"
	Dev  = "/dev"
)

const (
	// SharedMemory is the memory-backed tree POSIX shared memory lives in,
	// whose files are programs' own and not the kernel's.
	SharedMemory = Dev + "/shm"
	// CharDevices is where sysfs links a character device number to its
	// device.
	CharDevices = Sys + "/dev/char"
)

// The subsystems of devices that lys follows, as udev's events and the
// directories below Classes name them.
const (
	Backlight   = "backlight"
	DRM         = "drm"
	Graphics    = "graphics"
	HWMon       = "hwmon"
	Input       = "input"
	LEDs        = "leds"
	NVMe        = "nvme"
	Net         = "net"
	PowerSupply = "power_supply"
	Powercap    = "powercap"
	SCSIHost    = "scsi_host"
	Thermal     = "thermal"
	TTY         = "tty"
	Video4Linux = "video4linux"
	VTConsole   = "vtconsole"
	Wakeup      = "wakeup"
)

// ClassDir is where below a sysfs root it lists the devices of each
// subsystem, and Classes is that directory in the system's sysfs.
const (
	ClassDir = "class"
	Classes  = Sys + "/" + ClassDir
)

// What procfs shows a process, and a thread, of itself.
const (
	SelfExecutable  = Proc + "/self/exe"
	SelfDescriptors = Proc + "/self/fd"
	SelfStatus      = Proc + "/self/status"
	ThreadIO        = Proc + "/thread-self/io"
)
