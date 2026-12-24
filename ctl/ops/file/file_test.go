package file

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/urischeme"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func noon() time.Time { return time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC) }

// fakeFiles keeps what was asked of it.
type fakeFiles struct {
	did     []string
	failure error
}

func (f *fakeFiles) do(words ...any) error {
	f.did = append(f.did, strings.TrimSuffix(fmt.Sprintln(words...), "\n"))
	return f.failure
}

func (f *fakeFiles) Search(_ context.Context, q Query) ([]Found, error) {
	return []Found{{Path: "/home/ann/tax 2025.ods", Recent: true}, {Path: "/home/ann/old/Tax 2025", Folder: true}},
		f.do("search", q.Words, "in", q.In, q.Limit, q.Hidden)
}

func (f *fakeFiles) Openings(_ context.Context, targets []launch.Target, name string) ([]Opening, error) {
	openings := make([]Opening, len(targets))
	for i, target := range targets {
		openings[i] = Opening{Target: target, App: desktopentry.App{ID: desktopentry.FileID(cmp.Or(name, "viewer"))}}
	}
	return openings, nil
}

func (f *fakeFiles) Open(_ context.Context, openings []Opening) error {
	for _, o := range openings {
		if err := f.do("open", o.Target, "with", o.App.AppID()); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeFiles) Reveal(_ context.Context, locations []string) error {
	return f.do("reveal", locations)
}

func (f *fakeFiles) List(_ context.Context, location, password string) ([]Entry, error) {
	return []Entry{
		{Name: "photos", Location: location + "/photos", Folder: true, Modified: noon()},
		{Name: "report.pdf", Location: location + "/report.pdf", Size: 3 << 20, Modified: noon()},
	}, f.do("list", location, "password", password)
}

func (f *fakeFiles) Read(_ context.Context, part Part, password string) (Read, error) {
	held := Read{Location: part.Location, Size: 9, Content: op.ContentOf([]byte("notes\n"))}
	if part.Length > 0 {
		held.Next = part.Offset + 6
	}
	return held, f.do("read", part.Location, part.Offset, part.Length, "password", password)
}

func (f *fakeFiles) Write(_ context.Context, path, text string) error {
	return f.do("write", path, strconv.Quote(text))
}

func (f *fakeFiles) transfer(verb string, t Transfer) (Transferred, error) {
	done := Transferred{To: t.To, Files: t.Sources}
	if t.Existing == Skip {
		done = Transferred{To: t.To, Skipped: t.Sources}
	}
	return done, f.do(verb, t.Sources, "to", t.To, t.Existing, "password", t.Password)
}

func (f *fakeFiles) Copy(_ context.Context, t Transfer) (Transferred, error) {
	return f.transfer("copy", t)
}

func (f *fakeFiles) Move(_ context.Context, t Transfer) (Transferred, error) {
	return f.transfer("move", t)
}

func (f *fakeFiles) Trash(_ context.Context, paths []string) error { return f.do("trash", paths) }

func (f *fakeFiles) Trashed(context.Context) ([]Trashed, error) {
	return []Trashed{
		{Name: "notes.txt", Path: "/home/ann/notes.txt", Trashed: noon(), Trash: "/home/ann/.local/share/Trash"},
		{Name: "notes.2.txt", Path: "/home/ann/work/notes.txt", Trashed: noon(), Trash: "/home/ann/.local/share/Trash"},
		{Name: "notes.3.txt", Path: "/home/ann/work/notes.txt", Trashed: noon(), Trash: "/media/stick/.Trash-1000"},
	}, nil
}

func (f *fakeFiles) Restore(_ context.Context, t Trashed) error { return f.do("restore", t.Name) }

func (f *fakeFiles) EmptyTrash(context.Context) error { return f.do("empty") }

// fakeDrives is a mounted stick, a locked disk, the disk of the system and
// a phone.
type fakeDrives struct {
	drives  []Drive
	did     []string
	failure error
}

func newFakeDrives() *fakeDrives {
	return &fakeDrives{drives: []Drive{
		{Name: "STICK", Device: "/dev/sdb1", Kind: Volume, State: Mounted, MountedAt: []string{"/run/media/ann/STICK"}, Size: 16 << 30, Removable: true},
		{Name: "Backup", Device: "/dev/sdc1", Kind: Volume, State: Locked, Size: 2 << 40, Removable: true},
		{Name: "Data", Device: "/dev/sda2", Kind: Volume, State: Unmounted, Size: 512 << 30},
		{Name: "Pixel 7", Device: "mtp://1-3/", Kind: Phone, State: Unmounted, Removable: true},
	}}
}

func (f *fakeDrives) do(words ...string) error {
	f.did = append(f.did, strings.Join(words, " "))
	return f.failure
}

func (f *fakeDrives) Drives(context.Context) ([]Drive, error) { return slices.Clone(f.drives), nil }

func (f *fakeDrives) Follow(context.Context) iter.Seq2[[]Drive, error] {
	return func(yield func([]Drive, error) bool) {
		unlocked := slices.Clone(f.drives)
		unlocked[1].State, unlocked[1].MountedAt = Mounted, []string{"/run/media/ann/Backup"}
		for _, drives := range [][]Drive{f.drives, f.drives, unlocked, unlocked[1:]} {
			if !yield(drives, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(nil, f.failure)
		}
	}
}

func (f *fakeDrives) Mount(_ context.Context, d Drive, passphrase string) (Drive, error) {
	d.State, d.MountedAt = Mounted, []string{"/run/media/ann/" + d.Name}
	return d, f.do("mount", d.Device, passphrase)
}

func (f *fakeDrives) Unmount(_ context.Context, d Drive) error { return f.do("unmount", d.Device) }

func (f *fakeDrives) Eject(_ context.Context, d Drive) error { return f.do("eject", d.Device) }

type fakes struct {
	files  *fakeFiles
	drives *fakeDrives
}

func newFakes() fakes { return fakes{&fakeFiles{}, newFakeDrives()} }

func (f fakes) did() []string { return append(f.files.did, f.drives.did...) }

func (f fakes) on(console clitest.Console, args ...string) clitest.Outcome {
	return console.Run(noun(clitest.Service[files](f.files), clitest.Service[drives](f.drives)), append([]string{"file"}, args...)...)
}

// inUTC prints the times of a test as they are written in it.
func inUTC(t *testing.T) {
	t.Helper()
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
}

func TestCommands(t *testing.T) {
	inUTC(t)
	here := t.TempDir()
	t.Chdir(here)
	if err := os.WriteFile("a.txt", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	inHere := func(name string) string { return filepath.Join(here, name) }
	misused := func(verb string) string {
		return "\nRun 'lysctl file " + verb + " --help' for how to use it.\n"
	}
	const stick = `{"name":"STICK","device":"/dev/sdb1","kind":"volume","state":"mounted","mounted_at":["/run/media/ann/STICK"],"size":17179869184,"removable":true}`
	for _, tc := range []struct {
		args  []string
		input string
		want  clitest.Outcome
		did   []string
	}{
		{args: []string{"search", "tax", "2025"}, want: clitest.Outcome{Out: "tax 2025.ods\t/home/ann/tax 2025.ods\nTax 2025/\t/home/ann/old/Tax 2025\n"}, did: []string{"search tax 2025 in  50 false"}},
		{args: []string{"search", "tax", "--in", "old", "--limit", "2", "--hidden", "--json"}, want: clitest.Outcome{Out: `[{"path":"/home/ann/tax 2025.ods","folder":false,"recent":true},{"path":"/home/ann/old/Tax 2025","folder":true,"recent":false}]` + "\n"}, did: []string{"search tax in " + inHere("old") + " 2 true"}},
		{args: []string{"search", "tax", "--limit", "0"}, want: clitest.Outcome{Status: 2, Err: "lysctl file search: the limit 0 is not from 1 to 1000" + misused("search")}},

		{args: []string{"open", "a.txt", "https://example.org"}, want: clitest.Outcome{Out: urischeme.File + inHere("a.txt") + "\tviewer\nhttps://example.org\tviewer\n"}, did: []string{"open file://" + inHere("a.txt") + " with viewer", "open https://example.org with viewer"}},
		{args: []string{"open", "https://example.org", "--app", "gimp", "--json"}, want: clitest.Outcome{Out: `[{"target":"https://example.org","app":"gimp"}]` + "\n"}, did: []string{"open https://example.org with gimp"}},
		{args: []string{"reveal", "a.txt"}, want: clitest.Outcome{Out: inHere("a.txt") + "\n"}, did: []string{"reveal [" + inHere("a.txt") + "]"}},

		{args: []string{"list", "sftp://ann@host/srv"}, want: clitest.Outcome{Out: "photos/\t\t2026-03-04 12:00\nreport.pdf\t3.0 MiB\t2026-03-04 12:00\n"}, did: []string{"list sftp://ann@host/srv password "}},
		{args: []string{"list", "smb://host/share", "--password", "-"}, input: "hunter2\n", want: clitest.Outcome{Out: "photos/\t\t2026-03-04 12:00\nreport.pdf\t3.0 MiB\t2026-03-04 12:00\n"}, did: []string{"list smb://host/share password hunter2"}},
		{args: []string{"list", ".", "--json"}, want: clitest.Outcome{Out: `[{"name":"photos","location":"` + here + `/photos","folder":true,"link":false,"size":0,"modified":"2026-03-04T12:00:00Z"},{"name":"report.pdf","location":"` + here + `/report.pdf","folder":false,"link":false,"size":3145728,"modified":"2026-03-04T12:00:00Z"}]` + "\n"}, did: []string{"list " + here + " password "}},
		{args: []string{"list", "gopher://host/"}, want: clitest.Outcome{Status: 2, Err: `lysctl file list: LOCATION: parse the location "gopher://host/": no supported scheme (gopher)` + misused("list")}},

		{args: []string{"read", "a.txt"}, want: clitest.Outcome{Out: "notes\n"}, did: []string{"read " + inHere("a.txt") + " 0 0 password "}},
		{args: []string{"read", "smb://host/a", "--offset", "3", "--length", "6", "--password", "-", "--json"}, input: "hunter2\n", want: clitest.Outcome{Out: `{"location":"smb://host/a","size":9,"next":9,"text":"notes\n"}` + "\n"}, did: []string{"read smb://host/a 3 6 password hunter2"}},
		{args: []string{"read", "a.txt", "--offset=-1"}, want: clitest.Outcome{Status: 2, Err: "lysctl file read: read a part from 0 on and of up to 33554432 bytes" + misused("read")}},
		{args: []string{"read", "a.txt", "--length", "33554433"}, want: clitest.Outcome{Status: 2, Err: "lysctl file read: read a part from 0 on and of up to 33554432 bytes" + misused("read")}},
		{args: []string{"write", "a.txt", "--text", "-"}, input: "one\ntwo\n", want: clitest.Outcome{Status: 2, Err: "Write 8 B to " + inHere("a.txt") + ", in place of what it holds? There is nobody to ask; --yes says yes"}},
		{args: []string{"write", "a.txt", "--text", "-", "--yes"}, input: "one\ntwo\n", want: clitest.Outcome{Out: "8 B to " + inHere("a.txt") + "\n"}, did: []string{"write " + inHere("a.txt") + ` "one\ntwo\n"`}},
		{args: []string{"write", "a.txt", "-t", "", "--yes", "--json"}, want: clitest.Outcome{Out: `{"path":"` + inHere("a.txt") + `","bytes":0}` + "\n"}, did: []string{"write " + inHere("a.txt") + ` ""`}},
		{args: []string{"write", "a.txt", "--yes"}, want: clitest.Outcome{Status: 2, Err: "lysctl file write: --text is missing" + misused("write")}},

		{args: []string{"copy", "a.txt", "--to", "sftp://host/srv"}, want: clitest.Outcome{Out: "1 file to sftp://host/srv\n"}, did: []string{"copy [" + inHere("a.txt") + "] to sftp://host/srv keep-both password "}},
		{args: []string{"copy", "a.txt", "--to", ".", "--existing", "skip", "--json"}, want: clitest.Outcome{Out: `{"to":"` + here + `","files":[],"skipped":["` + inHere("a.txt") + `"]}` + "\n"}, did: []string{"copy [" + inHere("a.txt") + "] to " + here + " skip password "}},
		{args: []string{"copy", "a.txt"}, want: clitest.Outcome{Status: 2, Err: "lysctl file copy: --to is missing" + misused("copy")}},
		{args: []string{"move", "a.txt", "--to", "/srv", "--existing", "replace"}, want: clitest.Outcome{Status: 2, Err: "Replace what has the same name in /srv? There is nobody to ask; --yes says yes"}},
		{args: []string{"move", "a.txt", "--to", "/srv", "--existing", "replace", "--yes"}, want: clitest.Outcome{Out: "1 file to /srv\n"}, did: []string{"move [" + inHere("a.txt") + "] to /srv replace password "}},

		{args: []string{"trash", "a.txt", "/tmp/b"}, want: clitest.Outcome{Out: inHere("a.txt") + "\n/tmp/b\n"}, did: []string{"trash [" + inHere("a.txt") + " /tmp/b]"}},
		{args: []string{"trash", "a.txt", "--json"}, want: clitest.Outcome{Out: `{"paths":["` + inHere("a.txt") + `"]}` + "\n"}, did: []string{"trash [" + inHere("a.txt") + "]"}},
		{args: []string{"list-trash"}, want: clitest.Outcome{Out: "notes.txt\t/home/ann/notes.txt\t2026-03-04 12:00\nnotes.2.txt\t/home/ann/work/notes.txt\t2026-03-04 12:00\nnotes.3.txt\t/home/ann/work/notes.txt\t2026-03-04 12:00\n"}},
		{args: []string{"restore", "/home/ann/notes.txt", "notes.3.txt"}, want: clitest.Outcome{Out: "/home/ann/notes.txt\n/home/ann/work/notes.txt\n"}, did: []string{"restore notes.txt", "restore notes.3.txt"}},
		{args: []string{"restore", "notes.txt", "gone.txt"}, want: clitest.Outcome{Status: 1, Err: "lysctl file restore: the fake service: no trashed file is called \"gone.txt\"\n"}},
		{args: []string{"restore", "/home/ann/work/notes.txt"}, want: clitest.Outcome{Status: 1, Err: `2 trashed files are called "/home/ann/work/notes.txt"; name one of them by its name in the trash`}},
		{args: []string{"empty-trash"}, want: clitest.Outcome{Status: 2, Err: "Delete everything in the trash for good? There is nobody to ask; --yes says yes"}},
		{args: []string{"empty-trash", "--yes"}, want: clitest.Outcome{Out: "deleted 3 files\n"}, did: []string{"empty"}},
		{args: []string{"empty-trash", "--yes", "--json"}, want: clitest.Outcome{Out: `{"files":3}` + "\n"}, did: []string{"empty"}},

		{args: []string{"list-drives"}, want: clitest.Outcome{Out: "*\tSTICK\tmounted\t16.0 GiB\t/run/media/ann/STICK\t/dev/sdb1\n-\tBackup\tlocked\t2.0 TiB\t\t/dev/sdc1\n-\tData\tunmounted\t512.0 GiB\t\t/dev/sda2\n-\tPixel 7\tunmounted\t\t\tmtp://1-3/\n"}},
		{args: []string{"mount", "data"}, want: clitest.Outcome{Out: "Data\tmounted\t/run/media/ann/Data\n"}, did: []string{"mount /dev/sda2 "}},
		{args: []string{"mount", "/dev/sdb1", "--json"}, want: clitest.Outcome{Out: stick + "\n"}},
		{args: []string{"mount", "backup"}, want: clitest.Outcome{Status: 2, Err: "lysctl file mount: Backup is encrypted; give its passphrase" + misused("mount")}},
		{args: []string{"mount", "backup", "-p", "-"}, input: "correct horse\n", want: clitest.Outcome{Out: "Backup\tmounted\t/run/media/ann/Backup\n"}, did: []string{"mount /dev/sdc1 correct horse"}},
		{args: []string{"mount", "gone"}, want: clitest.Outcome{Status: 1, Err: "lysctl file mount: the fake service: no drive is called \"gone\"\n"}},
		{args: []string{"unmount", "/run/media/ann/STICK"}, want: clitest.Outcome{Out: "STICK\tunmounted\n"}, did: []string{"unmount /dev/sdb1"}},
		{args: []string{"unmount", "data"}, want: clitest.Outcome{Out: "Data\tunmounted\n"}},
		{args: []string{"eject", "stick"}, want: clitest.Outcome{Out: "STICK\tremoved\n"}, did: []string{"eject /dev/sdb1"}},
		{args: []string{"eject", "data"}, want: clitest.Outcome{Status: 2, Err: "lysctl file eject: Data is no drive to unplug; file unmount unmounts it" + misused("eject")}},
		{args: []string{"watch"}, want: clitest.Outcome{Out: "STICK\tmounted\t/run/media/ann/STICK\nBackup\tlocked\nData\tunmounted\nPixel 7\tunmounted\nBackup\tmounted\t/run/media/ann/Backup\nSTICK\tremoved\n"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			f := newFakes()
			got := f.on(clitest.Console{Input: tc.input}, tc.args...)
			if got.Status != tc.want.Status || got.Out != tc.want.Out || !strings.Contains(got.Err, tc.want.Err) || (tc.want.Err == "" && got.Err != "") {
				t.Errorf("got %+v\nwant %+v", got, tc.want)
			}
			if did := f.did(); !slices.Equal(did, tc.did) {
				t.Errorf("did %q, want %q", did, tc.did)
			}
		})
	}
}

// TestAPersonIsAsked holds the operations that lose something to a
// question, and those that do not to none.
func TestAPersonIsAsked(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		input string
		asked string
		done  bool
	}{
		{[]string{"empty-trash"}, "n\n", "Delete everything in the trash for good?", false},
		{[]string{"empty-trash"}, "y\n", "Delete everything in the trash for good?", true},
		{[]string{"copy", "/a", "--to", "/b", "--existing", "replace"}, "n\n", "Replace what has the same name in /b?", false},
		{[]string{"copy", "/a", "--to", "/b", "--existing", "replace"}, "y\n", "Replace what has the same name in /b?", true},
		{[]string{"copy", "/a", "--to", "/b"}, "", "", true},
		{[]string{"write", "/a", "--text", "a"}, "n\n", "Write 1 B to /a, in place of what it holds?", false},
		{[]string{"write", "/a", "--text", "a"}, "y\n", "Write 1 B to /a, in place of what it holds?", true},
	} {
		f := newFakes()
		console := clitest.Terminal
		console.Input = tc.input
		got := f.on(console, tc.args...)
		if !strings.Contains(got.Err, tc.asked) || (tc.asked == "" && got.Err != "") {
			t.Errorf("%q asked %q, want %q", tc.args, got.Err, tc.asked)
		}
		if done := len(f.did()) == 1; done != tc.done || (got.Status == 0) != tc.done {
			t.Errorf("%q answered %q: did %q, status %d", tc.args, tc.input, f.did(), got.Status)
		}
	}
}

func TestSecretsAreNotArguments(t *testing.T) {
	for _, args := range [][]string{
		{"list", "smb://host/share", "--password", "hunter2"},
		{"read", "smb://host/share/a", "--password", "hunter2"},
		{"copy", "/a", "--to", "smb://host/share", "--password=hunter2"},
		{"mount", "backup", "--passphrase", "hunter2"},
		{"list", "smb://ann:hunter2@host/share"},
	} {
		f := newFakes()
		if got := f.on(clitest.Console{}, args...); got.Status != 2 || strings.Contains(got.Out, "hunter2") || len(f.did()) > 0 {
			t.Errorf("%q: %+v, did %q", args, got, f.did())
		}
	}
}

func TestFailuresAreReported(t *testing.T) {
	for _, args := range []string{
		"search a", "open https://a", "reveal /a", "list /a", "read /a", "write /a --text a --yes", "copy /a --to /b", "move /a --to /b", "trash /a", "restore notes.txt", "empty-trash --yes",
		"mount data", "unmount stick", "eject stick", "watch",
	} {
		f := newFakes()
		f.files.failure = errors.New("the disk is full")
		f.drives.failure = f.files.failure
		if got := f.on(clitest.Console{}, strings.Fields(args)...); got.Status != 1 || !strings.HasSuffix(got.Err, "the disk is full\n") {
			t.Errorf("%s: %+v", args, got)
		}
	}
}

func TestTerminal(t *testing.T) {
	inUTC(t)
	for name, args := range map[string][]string{
		"list":        {"list", "/srv"},
		"list-drives": {"list-drives"},
		"list-trash":  {"list-trash"},
		"search":      {"search", "tax"},
		"copy":        {"copy", "/a", "--to", "/srv", "--existing", "skip"},
		"watch":       {"watch"},
	} {
		got := newFakes().on(clitest.Terminal, args...)
		if got.Status != 0 {
			t.Errorf("%q: %+v", args, got)
		}
		clitest.Golden(t, name+".golden", got.Out)
	}
}

func TestCompletions(t *testing.T) {
	for _, tc := range []struct {
		words []string
		want  string
	}{
		{[]string{"mount", ""}, "/dev/sdc1\tBackup\n/dev/sda2\tData\nmtp://1-3/\tPixel 7\n"},
		{[]string{"unmount", ""}, "/dev/sdb1\tSTICK\n"},
		{[]string{"eject", ""}, "/dev/sdb1\tSTICK\n/dev/sdc1\tBackup\nmtp://1-3/\tPixel 7\n"},
		{[]string{"restore", ""}, "notes.txt\t/home/ann/notes.txt\nnotes.2.txt\t/home/ann/work/notes.txt\nnotes.3.txt\t/home/ann/work/notes.txt\n"},
		{[]string{"copy", "/a", "--existing", ""}, "keep-both\nskip\nreplace\n"},
	} {
		f := newFakes()
		got := clitest.Run(noun(clitest.Service[files](f.files), clitest.Service[drives](f.drives)), append([]string{"__complete", "file"}, tc.words...)...)
		if !strings.HasPrefix(got.Out, tc.want) || strings.Count(got.Out, "\n") != strings.Count(tc.want, "\n")+1 {
			t.Errorf("%q completes to %q, want %q", tc.words, got.Out, tc.want)
		}
	}
}

func TestTouchedFiles(t *testing.T) {
	for _, tc := range []struct {
		verb, args string
		want       op.Files
		fails      string
	}{
		{"read", `{"location":"/srv/../a"}`, op.Files{Reads: []string{"/a"}}, ""},
		{"read", `{"location":"file:///c%20d"}`, op.Files{Reads: []string{"/c d"}}, ""},
		{"read", `{"location":"sftp://host/a"}`, op.Files{}, ""},
		{"write", `{"path":"/srv/../a","text":"a"}`, op.Files{Changes: []string{"/a"}}, ""},
		{"copy", `{"file":["/a","sftp://host/srv/b","file:///c%20d"],"to":"/to"}`, op.Files{Reads: []string{"/a", "/c d"}, Changes: []string{"/to/a", "/to/b", "/to/c d"}}, ""},
		{"copy", `{"file":["/a"],"to":"sftp://host/srv"}`, op.Files{Reads: []string{"/a"}}, ""},
		{"move", `{"file":["/a","sftp://host/srv/b"],"to":"/to"}`, op.Files{Reads: []string{"/a"}, Changes: []string{"/to/a", "/to/b", "/a"}}, ""},
		{"move", `{"file":["/a"],"to":"sftp://host/srv"}`, op.Files{Reads: []string{"/a"}, Changes: []string{"/a"}}, ""},
		{"trash", `{"path":["/a","/b"]}`, op.Files{Changes: []string{"/a", "/b"}}, ""},
		{"restore", `{"file":["notes.2.txt","/home/ann/notes.txt"]}`, op.Files{Changes: []string{"/home/ann/work/notes.txt", "/home/ann/notes.txt"}}, ""},
		{"restore", `{"file":["gone.txt"]}`, op.Files{}, `no trashed file is called "gone.txt"`},
	} {
		f := newFakes()
		got, err := opstest.Files(t, noun(clitest.Service[files](f.files), clitest.Service[drives](f.drives)), tc.verb, tc.args)
		if tc.fails != "" {
			if err == nil || !strings.Contains(err.Error(), tc.fails) {
				t.Errorf("%s %s: %v, want %s", tc.verb, tc.args, err, tc.fails)
			}
			continue
		}
		if err != nil || !slices.Equal(got.Reads, tc.want.Reads) || !slices.Equal(got.Changes, tc.want.Changes) || len(f.did()) > 0 {
			t.Errorf("%s %s touches %q, %v, want %q; did %q", tc.verb, tc.args, got, err, tc.want, f.did())
		}
	}
}

// changingTrash holds something else by the name each time it is listed.
type changingTrash struct {
	*fakeFiles

	listed int
}

func (c *changingTrash) Trashed(context.Context) ([]Trashed, error) {
	c.listed++
	return []Trashed{{Name: "notes.txt", Path: fmt.Sprintf("/home/ann/%d.txt", c.listed)}}, nil
}

func TestARestoreIsOfWhatItsFilesWereToldAs(t *testing.T) {
	for _, tc := range []struct {
		name string
		told bool
	}{{"asked about first", true}, {"not asked about", false}} {
		t.Run(tc.name, func(t *testing.T) {
			trash := &changingTrash{fakeFiles: &fakeFiles{}}
			var restore op.Operation
			for _, operation := range noun(clitest.Service[files](trash), clitest.Service[drives](newFakes().drives)).Operations() {
				if operation.Verb == "restore" {
					restore = operation
				}
			}
			call := restore.Call()
			if err := call.Decode([]byte(`{"file":["notes.txt"]}`)); err != nil {
				t.Fatal(err)
			}
			if tc.told {
				if told, err := call.Files(t.Context()); err != nil || !slices.Equal(told.Changes, []string{"/home/ann/1.txt"}) {
					t.Fatalf("it tells of %v, %v", told, err)
				}
			}
			result, err := call.Run(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			got, err := op.JSON(result.Data)
			if err != nil || !strings.Contains(string(got), `"/home/ann/1.txt"`) || trash.listed != 1 {
				t.Errorf("restored %s, %v after %d looks at the trash, want what was there at the first", got, err, trash.listed)
			}
		})
	}
}
