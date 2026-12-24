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

// What procfs shows a process, and a thread, of itself.
const (
	SelfExecutable  = Proc + "/self/exe"
	SelfDescriptors = Proc + "/self/fd"
	SelfStatus      = Proc + "/self/status"
	ThreadIO        = Proc + "/thread-self/io"
)
