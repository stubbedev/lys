package filebrowser

import (
	"bytes"
	"errors"
	"io"
	"log"
	"os"
	"os/user"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/xdg"
)

// WatchMounts calls changed (off the loop) each time the mount table
// changes, until stop is called: the kernel flags /proc/self/mounts
// with POLLPRI on every mount and unmount, and reading it again rearms
// the flag. A table that cannot be watched watches nothing.
func WatchMounts(changed func()) (stop func()) {
	table, err := os.Open("/proc/self/mounts")
	if err != nil {
		log.Printf("file browser: cannot follow the mounts: %v", err)
		return func() {}
	}
	quitR, quitW, err := os.Pipe()
	if err != nil {
		_ = table.Close()
		log.Printf("file browser: cannot follow the mounts: %v", err)
		return func() {}
	}
	tableFd, errT := intconv.Exact[int32](table.Fd())
	quitFd, errQ := intconv.Exact[int32](quitR.Fd())
	if err := errors.Join(errT, errQ); err != nil {
		_ = table.Close()
		_ = quitR.Close()
		_ = quitW.Close()
		log.Printf("file browser: cannot follow the mounts: %v", err)
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(io.Discard, table)
		fds := []unix.PollFd{
			{Fd: tableFd, Events: unix.POLLPRI | unix.POLLERR},
			{Fd: quitFd, Events: unix.POLLIN},
		}
		for {
			if _, err := unix.Poll(fds, -1); err != nil {
				if errors.Is(err, unix.EINTR) {
					continue
				}
				log.Printf("file browser: following the mounts: %v", err)
				return
			}
			if fds[1].Revents != 0 {
				return
			}
			if fds[0].Revents&(unix.POLLPRI|unix.POLLERR) != 0 {
				if _, err := table.Seek(0, io.SeekStart); err != nil {
					log.Printf("file browser: following the mounts: %v", err)
					return
				}
				_, _ = io.Copy(io.Discard, table)
				changed()
			}
		}
	}()
	return func() {
		_ = quitW.Close()
		<-done
		_ = quitR.Close()
		_ = table.Close()
	}
}

// SystemLocations reads the mount table for OtherLocations, as user
// with home sees it.
func SystemLocations(home, user string) func() []Place {
	return func() []Place { return OtherLocations(readMounts(), home, user) }
}

// SystemTrashDirs reads the data home and the mount table for
// fileops.Dirs: the home trash, then the trashes of the mounts user
// with home sees.
func SystemTrashDirs(home, user string) func() []string {
	return func() []string {
		data, _ := xdg.OS.DataHome()
		return fileops.Dirs(data, VisibleMounts(readMounts(), home, user), os.Getuid())
	}
}

// readMounts is the mount table, nil when it cannot be read.
func readMounts() io.Reader {
	data, err := os.ReadFile("/proc/self/mounts")
	if err != nil {
		log.Printf("file browser: cannot read the mounts: %v", err)
		return nil
	}
	return bytes.NewReader(data)
}

// CurrentUser is the user the mount places are seen by: $USER, else the
// account the process runs as, else empty.
func CurrentUser() string {
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}
