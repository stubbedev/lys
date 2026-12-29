// Package filestamp tells one state of a file from another without reading
// it.
package filestamp

import (
	"io/fs"
	"strconv"
	"syscall"
)

// Of is the state of the file that info is of: another once it is written or
// replaced, and the same once it is only moved.
func Of(info fs.FileInfo) string {
	stamp := strconv.FormatInt(info.ModTime().UnixNano(), 36) + "-" + strconv.FormatInt(info.Size(), 36)
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		stamp += "-" + strconv.FormatUint(stat.Ino, 36)
	}
	return stamp
}
