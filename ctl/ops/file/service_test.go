package file

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/filemanager"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/mtp/usb"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs/mtpfstest"
	"github.com/stubbedev/lys/desktop/vfs/passwords"
	"github.com/stubbedev/lys/desktop/vfs/sftpfs/sftptest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/sshagent"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretstest"
	"github.com/stubbedev/lys/shell/service/mtp"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/service/udisks/udiskstest"
)

// computer is a home folder with its own trash and session bus.
type computer struct {
	t    *testing.T
	home string
	dial *dial.Connections
}

func newComputer(t *testing.T) computer {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(xdg.DataHomeEnv, filepath.Join(home, "data"))
	t.Setenv(sshagent.SocketEnv, "")
	dbustest.Session(t)
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return computer{t, home, connections}
}

// run keeps the trashes of the machine the test runs on out of it.
func (c computer) run(console clitest.Console, args ...string) clitest.Outcome {
	c.t.Helper()
	on := onDisk(c.dial)
	client, err := on.Dial(c.t.Context())
	if err != nil {
		c.t.Fatal(err)
	}
	disk := client.(filesService)
	disk.trashes = func() []string { return fileops.Dirs(filepath.Join(c.home, "data"), nil, os.Getuid()) }
	fake := clitest.Service[files](disk)
	fake.Name, fake.Kind = on.Name, on.Kind
	return console.Run(noun(fake, onUDisks(c.dial)), append([]string{"file"}, args...)...)
}

func (c computer) want(out string, args ...string) {
	c.t.Helper()
	if got := c.run(clitest.Console{}, args...); got != (clitest.Outcome{Out: out}) {
		c.t.Errorf("%q: got %+v, want %q", args, got, out)
	}
}

// nothing is an empty list, which a person is told of.
func (c computer) nothing(why string, args ...string) {
	c.t.Helper()
	if got := c.run(clitest.Console{}, args...); got != (clitest.Outcome{Err: why + "\n"}) {
		c.t.Errorf("%q: got %+v, want %q", args, got, why)
	}
}

func (c computer) refused(status int, why string, args ...string) {
	c.t.Helper()
	if got := c.run(clitest.Console{}, args...); got.Status != status || !strings.Contains(got.Err, why) {
		c.t.Errorf("%q: got %+v, want %d and %q", args, got, status, why)
	}
}

func (c computer) write(name, text string) string {
	c.t.Helper()
	path := filepath.Join(c.home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		c.t.Fatal(err)
	}
	return path
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("%s holds %q, %v; want %q", path, got, err, want)
	}
}

func gone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s is there still: %v", path, err)
	}
}

func TestTheTrash(t *testing.T) {
	c := newComputer(t)
	notes, plan := c.write("notes.txt", "notes"), c.write("work/plan.txt", "plan")
	c.nothing("The trash is empty.", "list-trash")
	c.want(notes+"\n"+plan+"\n", "trash", notes, plan)
	gone(t, notes)
	gone(t, plan)
	c.want(plan+"\n", "restore", plan)
	holds(t, plan, "plan")
	c.write("notes.txt", "newer notes")
	c.refused(1, "restore", "restore", "notes.txt")
	holds(t, notes, "newer notes")
	c.refused(2, "nobody to ask", "empty-trash")
	c.want("deleted 1 file\n", "empty-trash", "--yes")
	c.nothing("The trash is empty.", "list-trash")
	c.refused(1, "no such file", "trash", filepath.Join(c.home, "nothing"))
}

func TestCopyAndMoveKeepWhatIsThere(t *testing.T) {
	c := newComputer(t)
	source, taken := c.write("a.txt", "new"), c.write("to/a.txt", "old")
	to := filepath.Dir(taken)
	c.want("0 files to "+to+"\t1 skipped\n", "copy", source, "--to", to, "--existing", "skip")
	holds(t, taken, "old")
	c.want("1 file to "+to+"\n", "copy", source, "--to", to)
	holds(t, taken, "old")
	if copies, err := filepath.Glob(filepath.Join(to, "a*.txt")); err != nil || len(copies) != 2 {
		t.Errorf("both are not kept: %q, %v", copies, err)
	}
	c.want("1 file to "+to+"\n", "copy", source, "--to", to, "--existing", "replace", "--yes")
	holds(t, taken, "new")
	elsewhere := filepath.Dir(c.write("else/b.txt", "b"))
	if got := c.run(clitest.Console{}, "move", source, "--to", elsewhere); got.Status != 0 {
		t.Errorf("move: %+v", got)
	}
	gone(t, source)
	holds(t, filepath.Join(elsewhere, "a.txt"), "new")
}

func TestRead(t *testing.T) {
	c := newComputer(t)
	text := c.write("a.txt", "Grüße\n")
	c.want("Grüße\n", "read", text)
	c.want("Grüße\n", "read", urischeme.File+text)
	c.want(`{"location":"`+text+`","size":8,"next":2,"text":"Gr"}`+"\n", "read", text, "--length", "3", "--json")
	c.want(`{"location":"`+text+`","size":8,"text":"üße\n"}`+"\n", "read", text, "--offset", "2", "--length", "6", "--json")
	c.want(`{"location":"`+text+`","size":100}`+"\n", "read", text, "--offset", "100", "--json")
	c.want(`{"location":"`+c.write("a.bin", "\xff\x00")+`","size":2,"data":"/wA="}`+"\n", "read", filepath.Join(c.home, "a.bin"), "--json")

	long := c.write("long", strings.Repeat("a", longestRead)+"b")
	c.refused(2, "read a part of that length", "read", long)
	c.want("b", "read", long, "--offset", strconv.Itoa(longestRead))

	c.refused(1, "is no file with a content of its own", "read", c.home)
	pipe := filepath.Join(c.home, "pipe")
	if err := unix.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	c.refused(1, "is no file with a content of its own", "read", pipe)
	c.refused(1, "no such file", "read", filepath.Join(c.home, "nothing"))
}

func TestWrite(t *testing.T) {
	c := newComputer(t)
	written := func(path string) { c.t.Helper(); c.want("3 B to "+path+"\n", "write", path, "--text", "new", "--yes") }
	mode := func(path string, want os.FileMode) {
		t.Helper()
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v, %v, want %v", path, info, err, want)
		}
	}
	link := func(to, name string) string {
		at := filepath.Join(c.home, name)
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	fresh := filepath.Join(c.home, "deep/er/a.txt")
	written(fresh)
	holds(t, fresh, "new")
	mode(fresh, newFile)

	script := c.write("script", "older and longer")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	linked := link(script, "linked")
	written(linked)
	holds(t, script, "new")
	mode(script, 0o755)
	if to, err := os.Readlink(linked); err != nil || to != script {
		t.Errorf("the link leads to %q, %v", to, err)
	}

	nowhere := filepath.Join(c.home, "nowhere")
	dangling := link(nowhere, "dangling")
	written(dangling)
	holds(t, dangling, "new")
	gone(t, nowhere)

	c.refused(1, "is no file with a content of its own", "write", c.home, "--text", "a", "--yes")
	c.refused(1, "not a directory", "write", script+"/a", "--text", "a", "--yes")
	c.refused(2, "nobody to ask", "write", script, "--text", "a")
	holds(t, script, "new")
}

func TestSearch(t *testing.T) {
	c := newComputer(t)
	tax, old := c.write("tax 2025.ods", ""), c.write("old/Tax 2024.ods", "")
	hidden := c.write(".tax/tax secret", "")
	c.want("tax 2025.ods\t"+tax+"\n", "search", "TAX", "2025")
	c.want("Tax 2024.ods\t"+old+"\n", "search", "tax", "--in", filepath.Dir(old))
	c.nothing("No file is called that.", "search", "nothing")
	if got := c.run(clitest.Console{}, "search", "secret", "--hidden"); !strings.Contains(got.Out, hidden) {
		t.Errorf("--hidden: %+v", got)
	}
	c.refused(1, "no folder", "search", "tax", "--in", tax)
}

func TestOpen(t *testing.T) {
	c := newComputer(t)
	desktop := openertest.New(t)
	desktop.Write(t, "data/mime/globs2", "50:image/png:*.png\n")
	viewer, browser := desktop.Handler(t, "viewer", mediatype.PNG), desktop.Handler(t, "browser", "x-scheme-handler/https")
	picture := c.write("a.png", "")
	c.want(urischeme.File+picture+"\tviewer\nhttps://example.org\tbrowser\n", "open", picture, "https://example.org")
	for tool, want := range map[openertest.Tool]string{viewer: urischeme.File + picture, browser: "https://example.org"} {
		if got := strings.TrimSuffix(tool.Ran(t), "|"); got != want {
			t.Errorf("%s ran with %q, want %q", tool.Name, got, want)
		}
	}
	c.want(urischeme.File+picture+"\tbrowser\n", "open", picture, "--app", "browser")
	browser.Ran(t)
	c.refused(1, "gopher", "open", "gopher://host/")
	c.refused(1, `no app is called "nothing"`, "open", picture, "--app", "nothing")
}

type manager struct{ shown chan []string }

func (m manager) ShowItems(uris []string, _ string) *dbus.Error {
	m.shown <- uris
	return nil
}

func TestReveal(t *testing.T) {
	c := newComputer(t)
	path := c.write("a b.txt", "")
	m := manager{shown: make(chan []string, 1)}
	release, err := dbusx.Serve(dbustest.SessionConn(t), dbusx.Service{Name: filemanager.BusName, Path: filemanager.Path, Interface: filemanager.Interface, Methods: m})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	c.want(path+"\n", "reveal", path)
	if got, want := <-m.shown, []string{urischeme.File + strings.ReplaceAll(path, " ", "%20")}; !slices.Equal(got, want) {
		t.Errorf("shown %q, want %q", got, want)
	}
	c.refused(1, "no such file", "reveal", path+"x")
}

func TestAServer(t *testing.T) {
	const user, password = "ann", "hunter2"
	c := newComputer(t)
	conn := dbustest.SessionConn(t)
	server := sftptest.Start(t, user, password)
	shared := filepath.Dir(c.write("shared/a.txt", "far"))
	at := vfs.Location{Server: server.Server(user), Path: shared}.String()
	near := t.TempDir()
	typed := clitest.Console{Input: password + "\n"}

	if got := c.run(typed, "list", at, "--password", "-"); got.Status != 1 || !strings.Contains(got.Err, "is not known; connect with the file manager first") {
		t.Errorf("an unknown host key: %+v", got)
	}
	c.write(".ssh/known_hosts", knownhosts.Line([]string{server.Addr}, server.Key)+"\n")
	c.refused(4, "give the password", "list", at)

	if got := c.run(typed, "list", at, "--password", "-", "--json"); got.Status != 0 || !strings.Contains(got.Out, `"location":"`+at+`/a.txt","folder":false`) {
		t.Errorf("list: %+v", got)
	}
	if got := c.run(typed, "read", at+"/a.txt", "--offset", "1", "--password", "-"); got != (clitest.Outcome{Out: "ar"}) {
		t.Errorf("read: %+v", got)
	}
	c.refused(4, "give the password", "read", at+"/a.txt")
	if got := c.run(typed, "read", at, "--password", "-"); got.Status != 1 || !strings.Contains(got.Err, "is a folder") {
		t.Errorf("read a folder: %+v", got)
	}
	if got := c.run(typed, "copy", at+"/a.txt", "--to", near, "--password", "-"); got != (clitest.Outcome{Out: "1 file to " + near + "\n"}) {
		t.Errorf("copy: %+v", got)
	}
	holds(t, filepath.Join(near, "a.txt"), "far")

	secretstest.Start(t, conn, "login")
	if err := passwords.Store(t.Context(), client.NewKeychain(conn), server.Server(user), vfs.Credentials{User: user, Password: password}); err != nil {
		t.Fatal(err)
	}
	b := c.write("b.txt", "near")
	c.want("1 file to "+at+"\n", "move", b, "--to", at)
	gone(t, b)
	holds(t, filepath.Join(shared, "b.txt"), "near")
}

const pixel = "mtp://1-3/"

func plugPhone(t *testing.T) {
	t.Helper()
	phones := mtpfstest.New()
	phones.Plug(mtpfstest.Device{
		USB:   usb.Device{Name: "1-3", Manufacturer: "Google", Product: "Pixel 7"},
		Files: map[string]string{"/Storage/notes.txt": "notes"},
	})
	shellbustest.Serve(t, dbustest.SessionConn(t), mtp.NewDaemon(phones.Source()).Export)
}

func TestAPhoneStaysMountedOnlyWhenItWas(t *testing.T) {
	c := newComputer(t)
	bus := udiskstest.Start(t)
	bus.Bus.UseAsSystemBus(t)
	plugPhone(t)
	state := func() string {
		return strings.Split(c.run(clitest.Console{}, "list-drives").Out, "\t")[2]
	}
	near := t.TempDir()
	c.want("1 file to "+near+"\n", "copy", pixel+"Storage/notes.txt", "--to", near)
	holds(t, filepath.Join(near, "notes.txt"), "notes")
	if got := state(); got != "unmounted" {
		t.Errorf("after a copy the phone is %s", got)
	}
	c.want("Google Pixel 7\tmounted\t"+pixel+"\n", "mount", "google pixel 7")
	if got := c.run(clitest.Console{}, "list", pixel+"Storage"); got.Status != 0 || !strings.HasPrefix(got.Out, "notes.txt\t5 B\t") {
		t.Errorf("list: %+v", got)
	}
	if got := state(); got != "mounted" {
		t.Errorf("after a list the mounted phone is %s", got)
	}
	c.want("Google Pixel 7\tunmounted\n", "unmount", pixel)
	c.want("Google Pixel 7\tremoved\n", "eject", pixel)
}

func TestAShellWithoutPhonesLeavesTheOtherDrives(t *testing.T) {
	c := newComputer(t)
	bus := udiskstest.Start(t)
	bus.Bus.UseAsSystemBus(t)
	bus.AddDrive(t, udisks.ManagerPath+"/drives/usb", udiskstest.Drive{Removable: true})
	bus.AddVolume(t, udisks.ManagerPath+"/block_devices/sdb1", udiskstest.Volume{Label: "STICK", Size: 1 << 30, Drive: udisks.ManagerPath + "/drives/usb"})
	shellbustest.Own(t, dbustest.SessionConn(t))
	c.want("-\tSTICK\tunmounted\t1.0 GiB\t\t/dev/sdb1\n", "list-drives")
}

func TestDrives(t *testing.T) {
	c := newComputer(t)
	bus := udiskstest.Start(t)
	bus.Bus.UseAsSystemBus(t)
	const usbDrive, disk = udisks.ManagerPath + "/drives/usb", udisks.ManagerPath + "/drives/disk"
	bus.AddDrive(t, usbDrive, udiskstest.Drive{Removable: true, Ejectable: true})
	bus.AddDrive(t, disk, udiskstest.Drive{})
	bus.AddVolume(t, udisks.ManagerPath+"/block_devices/sdb1", udiskstest.Volume{Label: "STICK", Size: 1 << 30, Drive: usbDrive})
	bus.AddVolume(t, udisks.ManagerPath+"/block_devices/sdc1", udiskstest.Volume{Size: 2 << 30, Drive: disk, Encrypted: true})

	list := strings.Split(strings.TrimSpace(c.run(clitest.Console{}, "list-drives").Out), "\n")
	slices.Sort(list)
	if want := []string{"-\t2.0 GiB volume\tlocked\t2.0 GiB\t\t/dev/sdc1", "-\tSTICK\tunmounted\t1.0 GiB\t\t/dev/sdb1"}; !slices.Equal(list, want) {
		t.Errorf("drives %q, want %q", list, want)
	}
	at := filepath.Join(bus.MountRoot, "STICKsdb1")
	c.want("STICK\tmounted\t"+at+"\n", "mount", "stick")
	bus.Busy.Store(true)
	c.refused(1, "in use", "unmount", at)
	bus.Busy.Store(false)
	c.want("STICK\tunmounted\n", "unmount", at)
	c.want("STICK\tremoved\n", "eject", "/dev/sdb1")

	c.refused(2, "is encrypted", "mount", "/dev/sdc1")
	wrong := clitest.Console{Input: "battery staple\n"}
	if got := c.run(wrong, "mount", "/dev/sdc1", "--passphrase", "-"); got.Status != 1 || strings.Contains(got.Err, "battery") {
		t.Errorf("the wrong passphrase: %+v", got)
	}
	right := clitest.Console{Input: bus.Passphrase + "\n"}
	if got := c.run(right, "mount", "/dev/sdc1", "--passphrase", "-"); got.Status != 0 || !strings.HasPrefix(got.Out, "2.0 GiB volume\tmounted\t"+bus.MountRoot) {
		t.Errorf("the right passphrase: %+v", got)
	}
}

func TestDrivesAreFollowed(t *testing.T) {
	c := newComputer(t)
	bus := udiskstest.Start(t)
	bus.Bus.UseAsSystemBus(t)
	const stick = udisks.ManagerPath + "/block_devices/sdb1"
	bus.AddVolume(t, stick, udiskstest.Volume{Label: "STICK", Size: 1 << 30})
	service, err := onUDisks(c.dial).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	volumes := udisks.New(bus.Client(t), sizeName)
	var states []State
	for drive, err := range changedDrives(service.Follow(t.Context())) {
		if err != nil {
			t.Fatal(err)
		}
		states = append(states, drive.State)
		if len(states) == 2 {
			break
		}
		if _, err := volumes.Mount(t.Context(), stick); err != nil {
			t.Fatal(err)
		}
	}
	if want := []State{Unmounted, Mounted}; !slices.Equal(states, want) {
		t.Errorf("states %q, want %q", states, want)
	}
}

func TestWithoutTheDriveService(t *testing.T) {
	c := newComputer(t)
	dbustest.Start(t).UseAsSystemBus(t)
	c.refused(3, "the drive service is not running", "list-drives")
}
