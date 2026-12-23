// Package mounttable reads and follows what is mounted, as far as a person
// is shown it.
package mounttable

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"log"
	"os"
	"os/user"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/procstat"
)

const tablePath = "/proc/self/mounts"

// Watch calls changed (off the loop) each time the mount table
// changes, until stop is called: the kernel flags /proc/self/mounts
// with POLLPRI on every mount and unmount, and reading it again rearms
// the flag. A table that cannot be watched watches nothing.
func Watch(changed func()) (stop func()) {
	table, err := os.Open(tablePath)
	if err != nil {
		log.Printf("mounts: cannot follow the mounts: %v", err)
		return func() {}
	}
	quitR, quitW, err := os.Pipe()
	if err != nil {
		_ = table.Close()
		log.Printf("mounts: cannot follow the mounts: %v", err)
		return func() {}
	}
	tableFd, errT := intconv.Exact[int32](table.Fd())
	quitFd, errQ := intconv.Exact[int32](quitR.Fd())
	if err := errors.Join(errT, errQ); err != nil {
		_ = table.Close()
		_ = quitR.Close()
		_ = quitW.Close()
		log.Printf("mounts: cannot follow the mounts: %v", err)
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
				log.Printf("mounts: following the mounts: %v", err)
				return
			}
			if fds[1].Revents != 0 {
				return
			}
			if fds[0].Revents&(unix.POLLPRI|unix.POLLERR) != 0 {
				if _, err := table.Seek(0, io.SeekStart); err != nil {
					log.Printf("mounts: following the mounts: %v", err)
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

// System are the mount points user with home is shown now.
func System(home, user string) []string { return Visible(read(), home, user) }

// Visible are the mount points of the table mounts that user with home is
// shown, each once, in its order: what gio's volume monitor shows for unix
// mounts, those under /media, /run/media/<user> and the home directory (not
// hidden ones). None for a nil table.
func Visible(mounts io.Reader, home, user string) []string {
	if mounts == nil {
		return nil
	}
	var paths []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(mounts)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		path := procstat.UnescapeMount(fields[1])
		if seen[path] || !userVisibleMount(path, home, user) {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	return paths
}

// userVisibleMount is g_unix_mount_guess_should_display's path rule.
func userVisibleMount(path, home, user string) bool {
	under := func(dir string) bool {
		rest, ok := strings.CutPrefix(path, dir+"/")
		return ok && rest != "" && !strings.HasPrefix(rest, ".") && !strings.Contains(rest, "/")
	}
	if under("/media") || (user != "" && under("/run/media/"+user)) {
		return true
	}
	if home != "" && home != "/" {
		rest, ok := strings.CutPrefix(path, home+"/")
		return ok && rest != "" && !strings.HasPrefix(rest, ".")
	}
	return false
}

// read is the mount table, nil when it cannot be read.
func read() io.Reader {
	data, err := os.ReadFile(tablePath)
	if err != nil {
		log.Printf("mounts: cannot read the mounts: %v", err)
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
