package widget

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget/css"
)

// chooserFace builds the test font.
func chooserFace(t *testing.T) render.Font {
	t.Helper()
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

// fixtureDirs is a deterministic listing source: two directories with
// mixed-case names, dot files, and files of several types.
var fixtureDirs = map[string][]FileEntry{
	"/home": {
		{Name: "Documents", Dir: true},
		{Name: "z-last.txt", Dir: false},
		{Name: "notes.md", Dir: false},
		{Name: ".hidden", Dir: false},
	},
	"/home/Documents": {
		{Name: "report.pdf", Dir: false},
		{Name: "photo.PNG", Dir: false},
		{Name: "budget.ods", Dir: false},
		{Name: "archive", Dir: true},
	},
}

func fixtureSource(dir string) ([]FileEntry, error) {
	entries, ok := fixtureDirs[dir]
	if !ok {
		return nil, os.ErrNotExist
	}
	out := make([]FileEntry, len(entries))
	copy(out, entries)
	return out, nil
}

var chooserFilters = []FileFilter{
	{Name: "Documents", Patterns: []string{"*.pdf", "*.md", "*.txt"}},
	{Name: "Images", Patterns: []string{"*.png"}},
	{Name: "All files"},
}

// funcFiles is a ChooserFiles of its parts, for a test that steers one.
type funcFiles struct {
	list   func(dir string) ([]FileEntry, error)
	exists func(path string) error
	home   string
}

func (f funcFiles) List(dir string) ([]FileEntry, error) { return f.list(dir) }

func (f funcFiles) Exists(path string) error { return f.exists(path) }

func (f funcFiles) Home() string { return f.home }

// listing is the fixture tree listed through list, homed at /home.
func listing(list func(dir string) ([]FileEntry, error)) funcFiles {
	return funcFiles{list: list, exists: func(string) error { return os.ErrNotExist }, home: "/home"}
}

// browse swaps what c browses and lists its directory again.
func browse(c *FileChooser, files ChooserFiles) {
	c.files = files
	c.refresh()
}

// newChooser builds a chooser over the fixture tree.
func newChooser(t *testing.T, mode FileMode, filters []FileFilter) *FileChooser {
	t.Helper()
	return NewFileChooser(TextFace{Font: chooserFace(t), Px: 14}, FileChooserConfig{Files: listing(fixtureSource), Mode: mode, StartDir: "/home", Filters: filters})
}

// rowFor finds the index of a name in the current listing.
func (c *FileChooser) rowFor(t *testing.T, name string) int {
	t.Helper()
	i, err := c.rowForErr(name)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func (c *FileChooser) rowForErr(name string) (int, error) {
	for i, e := range c.listing {
		if e.Name == name {
			return i, nil
		}
	}
	return 0, errNoRow{name}
}

type errNoRow struct{ name string }

func (e errNoRow) Error() string { return "no row named " + e.name }

// TestFileChooserOpenSingle covers the primary flow: navigation into a
// directory, filter matching (case-insensitive), activation applying a
// file, and the status line refusing a filter mismatch.
func TestFileChooserOpenSingle(t *testing.T) {
	c := newChooser(t, FileModeOpen, chooserFilters)
	if got := len(c.listing); got != 3 { // .hidden matches no Documents pattern
		t.Fatalf("listing = %v, want the three matching entries", c.listing)
	}
	if c.listing[0].Name != "Documents" {
		t.Errorf("directories do not sort first: %v", c.listing)
	}

	// Enter the directory, select a file, apply through the button.
	c.activate(c.rowFor(t, "Documents"))
	if c.Dir() != "/home/Documents" {
		t.Fatalf("navigate landed in %q", c.Dir())
	}
	c.list.Select(c.rowFor(t, "report.pdf"))
	paths, ok := c.Apply()
	if !ok || len(paths) != 1 || paths[0] != "/home/Documents/report.pdf" {
		t.Fatalf("apply = %v %v", paths, ok)
	}

	// The images filter re-lists without the PDF; the uppercase PNG
	// still passes the lowercase pattern.
	c.setFilter(1)
	if _, err := c.rowForErr("report.pdf"); err == nil {
		t.Error("the documents file stayed listed under the images filter")
	}
	c.list.Select(c.rowFor(t, "photo.PNG"))
	paths, ok = c.Apply()
	if !ok || paths[0] != "/home/Documents/photo.PNG" {
		t.Errorf("uppercase extension did not match: %v %v", paths, ok)
	}

	// Activation applies directly through OnApply, under the all-files
	// filter so every fixture file is listed.
	c.setFilter(2)
	var applied []string
	c.OnApply = func(p []string) { applied = p }
	c.activate(c.rowFor(t, "budget.ods"))
	if len(applied) != 1 || applied[0] != "/home/Documents/budget.ods" {
		t.Errorf("activation applied %v", applied)
	}
}

// TestFileChooserOpenMultiple covers the set selection and the
// directories-never-picked rule.
func TestFileChooserOpenMultiple(t *testing.T) {
	c := newChooser(t, FileModeOpenMultiple, nil)
	c.list.SelectAll()
	paths, ok := c.Apply()
	if !ok {
		t.Fatalf("apply over a full selection failed: %v", c.listing)
	}
	if len(paths) != 3 { // Documents is a directory
		t.Errorf("picked %v, want only the files", paths)
	}
	c.list.Reset()
	if _, ok := c.Apply(); ok {
		t.Error("an empty selection applied")
	}
}

// TestFileChooserFolder covers folder mode: a selected directory wins,
// otherwise the current directory applies, and the pointer passing
// over a directory does not select it.
func TestFileChooserFolder(t *testing.T) {
	c := newChooser(t, FileModeOpenFolder, nil)
	paths, ok := c.Apply()
	if !ok || paths[0] != "/home" {
		t.Fatalf("folder apply with no selection = %v %v", paths, ok)
	}
	SizeWithin(c.list, Size{W: 300, H: 1 << 20})
	c.list.Arrange(render.Rect{W: 300, H: 200})
	b := c.list.Children()[c.rowFor(t, "Documents")].(Boundser).Bounds()
	(&Router{Root: c.list}).Move(Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	if paths, ok = c.Apply(); !ok || paths[0] != "/home" {
		t.Fatalf("folder apply after hovering Documents = %v %v", paths, ok)
	}
	c.list.Select(c.rowFor(t, "Documents"))
	paths, ok = c.Apply()
	if !ok || paths[0] != "/home/Documents" {
		t.Errorf("selected folder apply = %v %v", paths, ok)
	}
}

// TestFileChooserSave covers the save flow: name validation, the
// selection mirror, and the separator refusal.
func TestFileChooserSave(t *testing.T) {
	c := newChooser(t, FileModeSave, chooserFilters)
	c.SetSaveName("report.pdf")
	paths, ok := c.Apply()
	if !ok || paths[0] != filepath.Join("/home", "report.pdf") {
		t.Fatalf("save apply = %v %v", paths, ok)
	}

	c.SetSaveName("")
	if _, ok := c.Apply(); ok {
		t.Error("an empty name applied")
	}
	c.SetSaveName("a/b.txt")
	if _, ok := c.Apply(); ok {
		t.Error("a name with a separator applied")
	}

	c.navigate("/home/Documents")
	c.list.Select(c.rowFor(t, "report.pdf"))
	if c.name.Text() != "report.pdf" {
		t.Errorf("selection did not mirror into the name row: %q", c.name.Text())
	}
	c.activate(c.rowFor(t, "report.pdf"))
	if c.name.Text() != "report.pdf" || c.list.Selected() != c.rowFor(t, "report.pdf") {
		t.Error("activating a file in save mode did not select it")
	}
}

// TestFileChooserClimbAndPlaces covers the places row: Up stops at the
// root, Home and Filesystem jump, and a missing directory keeps the
// chooser alive with a status.
func TestFileChooserClimbAndPlaces(t *testing.T) {
	c := newChooser(t, FileModeOpen, nil)
	c.navigate("/home/Documents")
	c.climb()
	if c.Dir() != "/home" {
		t.Fatalf("climb landed in %q", c.Dir())
	}
	c.navigate("/")
	c.climb()
	if c.Dir() != "/" {
		t.Errorf("climb above the root moved to %q", c.Dir())
	}
	browse(c, listing(func(string) ([]FileEntry, error) { return nil, os.ErrPermission }))
	c.navigate("/home")
	if _, ok := c.Apply(); !ok && c.Dir() == "" {
		t.Error("a listing failure broke the chooser")
	}
}

func TestFileChooserStartsAtItsFilesHome(t *testing.T) {
	files := listing(fixtureSource)
	files.home = "/home/Documents"
	c := NewFileChooser(TextFace{Font: chooserFace(t), Px: 14}, FileChooserConfig{Files: files, Mode: FileModeOpen})
	if c.Dir() != files.home {
		t.Errorf("started in %q, want the files' home %q", c.Dir(), files.home)
	}
	c.navigate("/")
	c.places.Children()[1].(*Button).OnClick()
	if c.Dir() != files.home {
		t.Errorf("the home place went to %q, want %q", c.Dir(), files.home)
	}
}

func TestTheLocalFilesAreHomedAtHomeOrTheRoot(t *testing.T) {
	for home, want := range map[string]string{"/home": "/home", "": "/", "relative": "/"} {
		files := OSFiles{Env: func(name string) string {
			if name == "HOME" {
				return home
			}
			return ""
		}}
		if got := files.Home(); got != want {
			t.Errorf("HOME=%q: home %q, want %q", home, got, want)
		}
	}
}

func TestANilFilesPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("NewFileChooser without Files did not panic")
		}
	}()
	NewFileChooser(TextFace{Font: chooserFace(t), Px: 14}, FileChooserConfig{Mode: FileModeOpen, StartDir: "/home"})
}

// TestFileChooserRecents covers the recents view: the place exists,
// the listing shows base names, and activation applies the full path.
func TestFileChooserRecents(t *testing.T) {
	c := newChooser(t, FileModeOpen, nil)
	c.SetRecentsSource(func() []string { return []string{"/home/Documents/report.pdf"} })
	c.navigate("")
	if got := c.Dir(); got != "" {
		t.Fatalf("recents view reports dir %q", got)
	}
	var applied []string
	c.OnApply = func(p []string) { applied = p }
	c.activate(c.rowFor(t, "report.pdf"))
	if len(applied) != 1 || applied[0] != "/home/Documents/report.pdf" {
		t.Errorf("recents activation applied %v", applied)
	}
}

// TestFileChooserOsSourceOrder pins the default listing over a real
// directory: dot files hidden, directories first, case-insensitive.
func TestFileChooserOsSourceOrder(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".secret", "Zebra.txt", "apple.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := OSFiles{}.List(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	want := []string{"sub", "apple.txt", "Zebra.txt"}
	if len(names) != len(want) {
		t.Fatalf("os listing = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("os listing = %v, want %v", names, want)
		}
	}
}

// TestGoldenFileChooser pins the picker's painted look in open and
// save mode over the fixture listing.
func TestGoldenFileChooser(t *testing.T) {
	face := goldenFace(t)
	th := DarkTheme()
	open := NewFileChooser(TextFace{Font: face, Px: 14}, FileChooserConfig{Files: listing(fixtureSource), Mode: FileModeOpen, StartDir: "/home/Documents", Filters: chooserFilters})
	NewGolden(t, open, "filechooser-open", goldenTheme(th), goldenFrame(400, 300))

	save := NewFileChooser(TextFace{Font: face, Px: 14}, FileChooserConfig{Files: listing(fixtureSource), Mode: FileModeSave, StartDir: "/home", Filters: chooserFilters})
	save.SetSaveName("report.pdf")
	NewGolden(t, save, "filechooser-save", goldenTheme(th), goldenFrame(400, 320))
}

type chooserLoop struct {
	mu     sync.Mutex
	queued []func()
}

func installChooserLoop(t *testing.T) *chooserLoop {
	t.Helper()
	l := &chooserLoop{}
	SetInvoker(func(fn func()) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.queued = append(l.queued, fn)
	})
	t.Cleanup(func() { SetInvoker(nil) })
	return l
}

func (l *chooserLoop) drain() int {
	l.mu.Lock()
	fns := l.queued
	l.queued = nil
	l.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
	return len(fns)
}

func (l *chooserLoop) pumpFor(t *testing.T, n int) {
	t.Helper()
	ran := 0
	waittest.Until(t, func() bool {
		ran += l.drain()
		return ran >= n
	}, strconv.Itoa(n)+" listing answers")
}

func countedSource(release chan struct{}) (func(dir string) ([]FileEntry, error), *atomic.Int32, *atomic.Int32) {
	loop := goroutineID()
	var reads, onLoop atomic.Int32
	return func(dir string) ([]FileEntry, error) {
		reads.Add(1)
		if goroutineID() == loop {
			onLoop.Add(1)
		}
		<-release
		return fixtureSource(dir)
	}, &reads, &onLoop
}

func TestFileChooserReadsNothingOnTheLoop(t *testing.T) {
	loop := installChooserLoop(t)
	release := make(chan struct{})
	src, reads, onLoop := countedSource(release)
	c := NewFileChooser(TextFace{Font: chooserFace(t), Px: 14}, FileChooserConfig{Files: listing(src), Mode: FileModeOpen, StartDir: "/home", Filters: chooserFilters})
	c.navigate("/home/Documents")
	if got := c.Dir(); got != "/home/Documents" {
		t.Errorf("Dir = %q right after navigating", got)
	}
	if len(c.listing) != 0 {
		t.Errorf("listing = %v before any answer", c.listing)
	}
	close(release)
	loop.pumpFor(t, 2)
	if got := onLoop.Load(); got != 0 {
		t.Errorf("%d of %d reads on the loop, want none", got, reads.Load())
	}
	if _, err := c.rowForErr("report.pdf"); err != nil {
		t.Errorf("the last directory did not fill the view: %v, have %v", err, c.listing)
	}
	if _, err := c.rowForErr("Documents"); err == nil {
		t.Error("the directory left since answered into the view")
	}
}

func TestFileChooserFilterReadsNothing(t *testing.T) {
	c := newChooser(t, FileModeOpen, chooserFilters)
	c.navigate("/home/Documents")
	reads := 0
	c.files = listing(func(dir string) ([]FileEntry, error) {
		reads++
		return fixtureSource(dir)
	})
	before := len(c.listing)
	c.setFilter(2)
	if reads != 0 {
		t.Errorf("%d reads on a filter change", reads)
	}
	if len(c.listing) <= before {
		t.Errorf("all-files listing has %d rows, documents had %d", len(c.listing), before)
	}
}

func TestFileChooserBoundsListingsOut(t *testing.T) {
	loop := installChooserLoop(t)
	release := make(chan struct{})
	c := newChooser(t, FileModeOpen, nil)
	loop.pumpFor(t, 1)
	src, reads, _ := countedSource(release)
	browse(c, listing(src))
	for range 3 * maxChooserListings {
		c.navigate("/home/Documents")
	}
	c.navigate("/home")
	waittest.Until(t, func() bool { return reads.Load() >= maxChooserListings }, strconv.Itoa(maxChooserListings)+" reads to start")
	if got := c.listings; got != maxChooserListings {
		t.Errorf("%d listings out, want the bound %d", got, maxChooserListings)
	}
	close(release)
	loop.pumpFor(t, maxChooserListings+1)
	if _, err := c.rowForErr("Documents"); err != nil {
		t.Errorf("the view did not land on the last directory: %v, have %v", err, c.listing)
	}
}

func TestFileChooserShowsAListingFailure(t *testing.T) {
	c := newChooser(t, FileModeOpen, nil)
	browse(c, listing(func(string) ([]FileEntry, error) { return nil, os.ErrPermission }))
	if got := c.status.Text(); !strings.Contains(got, "permission") {
		t.Errorf("status = %q, want the failure", got)
	}
	browse(c, listing(fixtureSource))
	if got := c.status.Text(); got != "" {
		t.Errorf("status = %q after a good listing", got)
	}
}

func countedStat(release chan struct{}, exists map[string]bool) (func(path string) error, *atomic.Int32, *atomic.Int32) {
	loop := goroutineID()
	var stats, onLoop atomic.Int32
	return func(path string) error {
		stats.Add(1)
		if goroutineID() == loop {
			onLoop.Add(1)
		} else {
			<-release
		}
		if exists[path] {
			return nil
		}
		return os.ErrNotExist
	}, &stats, &onLoop
}

func saveProbe(t *testing.T, name string) (exists bool, stats, onLoop int32) {
	t.Helper()
	loop := installChooserLoop(t)
	release := make(chan struct{})
	stat, statCount, onLoopCount := countedStat(release, map[string]bool{"/home/Documents/report.pdf": true})
	files := listing(fixtureSource)
	files.exists = stat
	c := NewFileChooser(TextFace{Font: chooserFace(t), Px: 14}, FileChooserConfig{Files: files, Mode: FileModeSave, StartDir: "/home/Documents", Filters: chooserFilters})
	c.SetSaveName(name)
	paths, ok := c.Apply()
	if !ok || len(paths) != 1 {
		t.Fatalf("Apply = %v, %v", paths, ok)
	}
	answered := false
	c.ProbeExists(paths[0], func(e bool) { exists, answered = e, true })
	if answered {
		t.Fatal("the probe answered before its stat was released")
	}
	close(release)
	waittest.Until(t, func() bool {
		loop.drain()
		return answered
	}, "the probe to answer")
	return exists, statCount.Load(), onLoopCount.Load()
}

func TestASaveOntoAnExistingNameStatsOffTheLoop(t *testing.T) {
	exists, stats, onLoop := saveProbe(t, "report.pdf")
	if !exists {
		t.Error("probe answered missing, want an existing file")
	}
	if stats != 1 || onLoop != 0 {
		t.Errorf("%d stats, %d on the loop, want one off the loop", stats, onLoop)
	}
}

func TestASaveOntoANewNameIsReportedMissing(t *testing.T) {
	exists, stats, onLoop := saveProbe(t, "new.pdf")
	if exists {
		t.Error("probe answered existing, want a missing file")
	}
	if stats != 1 || onLoop != 0 {
		t.Errorf("%d stats, %d on the loop, want one off the loop", stats, onLoop)
	}
}

// The places buttons drew their labels in the on-accent color, meant
// for text on an accent fill, on buttons with no such fill: dark text
// on a dark button. Each reads at WCAG AA against its own button.
func TestFileChooserPlacesReadAgainstTheirButtons(t *testing.T) {
	c := newChooser(t, FileModeOpen, nil)
	for i, w := range c.places.Children() {
		b := w.(*Button)
		sz := SizeWithin(b, Size{W: 400, H: 100})
		b.Arrange(render.Rect{W: sz.W, H: sz.H})
		data := make([]byte, render.Stride(sz.W)*sz.H)
		cv := render.New(data, render.Stride(sz.W), sz.W, sz.H)
		cv.Clear(render.Rect{W: sz.W, H: sz.H}, Current().Bg)
		b.Paint(cv)
		at := func(x, y int) Color {
			i := y*render.Stride(sz.W) + x*4
			return render.RGBA(data[i], data[i+1], data[i+2], 255)
		}
		bg := at(2, sz.H/2)
		best := 0.0
		for y := range sz.H {
			for x := range sz.W {
				best = max(best, contrastRatio(at(x, y), bg))
			}
		}
		if best < wcagAA {
			t.Errorf("place %d reads at %.2f:1 against its button", i, best)
		}
	}
}

// A listing's names started on the list's very edge, directories dim
// as if disabled and nothing told a folder from a file. Each row insets
// a folder or file symbol by a card list's row inset, its name after it in
// the text color, directory or not (#362).
func TestFileChooserRowsInsetTheirKindAndName(t *testing.T) {
	c := newChooser(t, FileModeOpen, nil)
	for i, e := range c.model.entries {
		row := c.model.Row(i).(*Box)
		row.Arrange(render.Rect{W: 300, H: 28})
		kids := row.Children()
		sym, name := kids[0].(*Symbol), kids[1].(*Label)
		if got := sym.Bounds().X - row.Bounds().X; got != CardListRowInset() {
			t.Errorf("%s: the symbol starts %dpx into its row, want %d", e.Name, got, CardListRowInset())
		}
		want := SymbolFile
		if e.Dir {
			want = SymbolFolder
		}
		if sym.Kind() != want || name.Bounds().X <= sym.Bounds().X+sym.Bounds().W {
			t.Errorf("%s: symbol %v at %v, name at %v; want the %v before the name", e.Name, sym.Kind(), sym.Bounds(), name.Bounds(), want)
		}
		if name.color != Current().Text {
			t.Errorf("%s: name in %08x, want the text color", e.Name, uint32(name.color))
		}
	}
}

// The place buttons are framed outline buttons, and an empty status
// line takes no room in the column (#362).
func TestFileChooserPlacesAreFramedAndAnEmptyStatusTakesNoRoom(t *testing.T) {
	c := newChooser(t, FileModeOpen, nil)
	for i, w := range c.places.Children() {
		if !HasClass(w, css.Outline) {
			t.Errorf("place %d is not an outline button", i)
		}
	}
	if IsVisible(c.status) {
		t.Error("an empty status line is shown")
	}
	c.SetStatus("No such folder")
	if !IsVisible(c.status) {
		t.Error("a status line with text is hidden")
	}
	c.SetStatus("")
	if IsVisible(c.status) {
		t.Error("a cleared status line is still shown")
	}
}
