package meter

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/power/energy"
)

func TestAProcessThatGoesAwayBehindItsOpenDirectoryIsGone(t *testing.T) {
	child := exec.Command(kernfs.SelfExecutable, "-test.run=^$")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	s := sampler{files: newFiles(), m: Meter{Proc: kernfs.Proc}, texts: texts{}, seen: map[energy.DRMClient]bool{}}
	pid := uint32(child.Process.Pid)
	dir, err := s.OpenDirAt(unix.AT_FDCWD, []byte(kernfs.Proc+"/"+strconv.Itoa(child.Process.Pid)))
	if waitErr := child.Wait(); err != nil || waitErr != nil {
		t.Fatal(errors.Join(err, waitErr))
	}
	defer func() { _ = unix.Close(dir) }()
	if p, _, err := s.readProcessAt(dir, pid); !Gone(err) {
		t.Errorf("a process that ended was read as %+v, %v; want it gone", p, err)
	}
	if p, alive, err := s.process(pid); alive || err != nil {
		t.Errorf("a process that ended sampled as %+v, %v, %v; want it skipped", p, alive, err)
	}
	if p, alive, err := s.process(uint32(os.Getpid())); !alive || err != nil || p.Command == "" || len(p.Threads) == 0 {
		t.Errorf("this process sampled as %+v, %v, %v", p, alive, err)
	}
}

func TestGoneIsWhatTheKernelAnswersForWhatWentAway(t *testing.T) {
	for err, want := range map[error]bool{
		fs.ErrNotExist: true,
		unix.ENOENT:    true,
		unix.ESRCH:     true,
		unix.ENODEV:    true,
		unix.EACCES:    false,
		unix.EIO:       false,
		nil:            false,
	} {
		if got := Gone(err); got != want {
			t.Errorf("Gone(%v) = %v, want %v", err, got, want)
		}
		if err == nil {
			continue
		}
		if got := Gone(fmt.Errorf("process 40: %w", err)); got != want {
			t.Errorf("Gone of %v wrapped = %v, want %v", err, got, want)
		}
	}
}
