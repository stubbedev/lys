package report

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type clock struct{ at time.Duration }

func (c *clock) now() time.Duration { return c.at }

func TestReportsToAFullPipeNobodyReadsReturnAndCountWhatTheyDropped(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := unix.FcntlInt(w.Fd(), unix.F_SETPIPE_SZ, 4096); err != nil {
		t.Fatal(err)
	}
	const reports = 1000
	log := Start(w, (&clock{}).now)
	for i := range reports {
		log.Report(fmt.Errorf("report %d %s", i, strings.Repeat("x", 200)))
	}
	read := make(chan []byte)
	go func() {
		b, _ := io.ReadAll(r)
		read <- b
	}()
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out := <-read
	written := bytes.Count(out, []byte(" xxx"))
	dropped := 0
	for line := range strings.Lines(string(out)) {
		if n, ok := strings.CutSuffix(line, " reports dropped while stderr took none\n"); ok {
			d, err := strconv.Atoi(strings.TrimPrefix(n, prefix))
			if err != nil {
				t.Fatalf("dropped line %q: %v", line, err)
			}
			dropped += d
		}
	}
	if dropped == 0 {
		t.Fatalf("no report was dropped into a 4 KiB pipe nobody read; wrote %d", written)
	}
	if written+dropped != reports {
		t.Errorf("%d written and %d dropped, want %d in all", written, dropped, reports)
	}
}

func TestAPersistentErrorIsWrittenOncePerInterval(t *testing.T) {
	var out bytes.Buffer
	c := &clock{}
	log := Start(&out, c.now)
	same := errors.New("the overlay plane was refused")
	for range 100 {
		log.Report(same)
		c.at += time.Millisecond
	}
	c.at = Interval
	log.Report(same)
	log.Report(same)
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	want := prefix + "the overlay plane was refused\n" +
		prefix + "the overlay plane was refused (100 more times)\n" +
		prefix + "the overlay plane was refused (1 more times)\n"
	if out.String() != want {
		t.Errorf("wrote\n%s\nwant\n%s", out.String(), want)
	}
}

func TestDifferentErrorsAreEachWritten(t *testing.T) {
	var out bytes.Buffer
	c := &clock{}
	log := Start(&out, c.now)
	log.Report(errors.New("a"))
	log.Report(errors.New("a"))
	log.Report(errors.New("b"))
	log.Report(errors.New("a"))
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	want := prefix + "a\n" + prefix + "a (1 more times)\n" + prefix + "b\n" + prefix + "a\n"
	if out.String() != want {
		t.Errorf("wrote\n%s\nwant\n%s", out.String(), want)
	}
}

func TestAFailedWriteIsReturnedByClose(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	log := Start(w, (&clock{}).now)
	log.Report(errors.New("nobody reads this"))
	if err := log.Close(); !errors.Is(err, unix.EPIPE) {
		t.Errorf("Close() = %v, want EPIPE", err)
	}
}
