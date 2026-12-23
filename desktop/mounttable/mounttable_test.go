package mounttable

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestVisibleIsWhatAPersonIsShown(t *testing.T) {
	table := strings.Join([]string{
		"/dev/nvme0n1p2 / ext4 rw 0 0",
		"proc /proc proc rw 0 0",
		"/dev/sda1 /run/media/u/USB\\040STICK vfat rw 0 0",
		"/dev/sda2 /run/media/other/THEIRS vfat rw 0 0",
		"/dev/sdb1 /media/Backup ext4 rw 0 0",
		"/dev/sdb1 /media/Backup ext4 rw 0 0",
		"/dev/sdc1 /home/u/Mounts ext4 rw 0 0",
		"/dev/sdc2 /home/u/.cache/x ext4 rw 0 0",
		"tmpfs /run/user/1000 tmpfs rw 0 0",
	}, "\n")
	want := []string{"/run/media/u/USB STICK", "/media/Backup", "/home/u/Mounts"}
	if got := Visible(strings.NewReader(table), "/home/u", "u"); !slices.Equal(got, want) {
		t.Errorf("mounts = %q, want %q", got, want)
	}
	if got := Visible(nil, "/home/u", "u"); got != nil {
		t.Errorf("without a table = %q", got)
	}
}

func TestWatchStops(t *testing.T) {
	stop := Watch(func() {})
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	waittest.For(t, done, "the mount watch to stop")
}
