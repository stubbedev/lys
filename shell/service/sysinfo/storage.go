package sysinfo

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/procstat"
)

// Disk is one mounted filesystem.
type Disk struct {
	MountPoint     string
	Filesystem     string
	TotalBytes     uint64
	AvailableBytes uint64
	UsedBytes      uint64
}

// ignoredFilesystems are the pseudo, special, tmpfs, and network
// filesystems storage leaves out.
var ignoredFilesystems = map[string]bool{
	"rootfs": true, "sysfs": true, "proc": true, "devtmpfs": true, "cgroup": true, "cgroup2": true,
	"pstore": true, "squashfs": true, "rpc_pipefs": true, "iso9660": true, "devpts": true,
	"hugetlbfs": true, "mqueue": true, "tmpfs": true, "cifs": true, "nfs": true, "nfs4": true,
}

// Disks reads /proc/mounts: the
// ignored filesystems and mount points under /sys, /proc, and /run
// (except /run/media) are skipped, one disk per mount point, and a
// filesystem statfs reports as empty is left out.
func (k Kernel) Disks() []Disk { return k.disks(func(string) bool { return true }) }

// DisksAt is Disks for the mount points in paths: statfs on any other
// mount would only cost a syscall, and can wake a sleeping or remote one.
func (k Kernel) DisksAt(paths []string) []Disk {
	return k.disks(func(mount string) bool {
		return slices.ContainsFunc(paths, func(p string) bool { return mount == p || mount == filepath.Clean(p) })
	})
}

// DiskOf is the disk path is on: of the mount points holding it, the
// nearest; false when no disk Disks lists holds it.
func (k Kernel) DiskOf(path string) (Disk, bool) {
	clean := filepath.Clean(path)
	holds := func(mount string) bool {
		return mount == "/" || clean == mount || strings.HasPrefix(clean, mount+"/")
	}
	var nearest Disk
	found := false
	for _, d := range k.disks(holds) {
		if !found || len(d.MountPoint) > len(nearest.MountPoint) {
			nearest, found = d, true
		}
	}
	return nearest, found
}

func (k Kernel) disks(wanted func(mount string) bool) []Disk {
	data, err := os.ReadFile(filepath.Join(k.proc, "mounts"))
	if err != nil {
		return nil
	}
	var out []Disk
	seen := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		spec, file, fstype := fields[0], procstat.UnescapeMount(fields[1]), fields[2]
		if ignoredFilesystems[fstype] || strings.HasPrefix(file, kernfs.Sys) || strings.HasPrefix(file, kernfs.Proc) ||
			(strings.HasPrefix(file, "/run") && !strings.HasPrefix(file, "/run/media")) || strings.HasPrefix(spec, "sunrpc") {
			continue
		}
		if seen[file] {
			continue
		}
		if !wanted(file) {
			continue
		}
		total, available, ok := k.statfs(file)
		if !ok {
			continue
		}
		seen[file] = true
		out = append(out, Disk{MountPoint: file, Filesystem: fstype, TotalBytes: total, AvailableBytes: available, UsedBytes: satSub(total, available)})
	}
	return out
}

// statfs is block size times blocks and times
// available blocks; a zero total is no disk.
func statfs(path string) (total, available uint64, ok bool) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, false
	}
	bsize, err := intconv.Exact[uint64](st.Bsize)
	if err != nil {
		return 0, 0, false
	}
	total = bsize * st.Blocks
	if total == 0 {
		return 0, 0, false
	}
	return total, bsize * st.Bavail, true
}

// Storage is the mount points together.
type Storage struct {
	UsagePercent   float32
	UsedBytes      uint64
	TotalBytes     uint64
	AvailableBytes uint64
	// Filesystem is the one disk's type; Multiple marks several.
	Filesystem string
	Multiple   bool
}

// AggregateStorage is the disks whose mount point
// is one of paths exactly, summed; false when none is (or no path is
// given).
func AggregateStorage(disks []Disk, paths []string) (Storage, bool) {
	var matched []Disk
	for _, p := range paths {
		for _, d := range disks {
			if d.MountPoint == filepath.Clean(p) || d.MountPoint == p {
				matched = append(matched, d)
				break
			}
		}
	}
	if len(matched) == 0 {
		return Storage{}, false
	}
	var s Storage
	for _, d := range matched {
		s.UsedBytes += d.UsedBytes
		s.TotalBytes += d.TotalBytes
		s.AvailableBytes += d.AvailableBytes
	}
	s.UsagePercent = float32(s.UsedBytes) / float32(s.TotalBytes) * 100
	if len(matched) == 1 {
		s.Filesystem = matched[0].Filesystem
	} else {
		s.Multiple = true
	}
	return s, true
}
