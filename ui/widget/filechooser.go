package widget

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/ui/widget/css"
)

// FileChooser is the pure-Go file picker behind app.OpenFileDialog and
// app.SaveFileDialog (#82): a places row, the current directory's
// listing, filters, a name row in save mode, and Apply validation. It
// is the whole picker lys-ui needs - List, Entry, Dropdown, and Button
// are the parts - so it works on any compositor with no portal in
// sight; the directory listing comes from an injected source, the seam
// tests and any future portal backend plug into.
//
// Navigation: Up climbs one directory, the place buttons jump home, to
// the filesystem root, or into the recents view, and activating a row
// enters a directory or applies a file. Apply validates: an empty
// selection, an empty name, or a name carrying a path separator sets
// the status line and applies nothing.
//
// Listing a directory waits on the disk, so it runs off the loop: the
// view clears at once and fills when the answer comes, and an answer to a
// view left since is dropped. Without an invoker (no loop to answer on,
// the state before an Application exists) it runs inline.
type FileChooser struct {
	composite
	face   render.Font
	sizePx float64

	mode    FileMode
	filters []FileFilter
	filter  int
	files   ChooserFiles
	recents func() []string

	dir         string
	all         []FileEntry
	listing     []FileEntry
	recentAt    []string
	inRecents   bool
	viewGen     uint64
	listings    int
	listingOwed bool

	column     *Box
	places     *Box
	path       *Label
	list       *List
	model      *chooserModel
	name       *Entry
	filterDrop *Dropdown
	status     *Label

	// OnApply, when set, receives every validated apply: the chosen
	// absolute paths (one in save and single-open mode, the selection
	// in multiple mode, a directory in folder mode).
	OnApply func(paths []string)
}

// FileMode is what a FileChooser is picking.
type FileMode uint8

const (
	// FileModeOpen picks one existing file.
	FileModeOpen FileMode = iota
	// FileModeOpenMultiple picks any set of existing files.
	FileModeOpenMultiple
	// FileModeOpenFolder picks one directory (the current one when no
	// row is selected).
	FileModeOpenFolder
	// FileModeSave names a file in the current directory; overwrite
	// confirmation is the caller's policy on the absolute path Apply
	// returned.
	FileModeSave
)

// FileFilter names one set of acceptable files: Patterns are shell
// globs matched against the base name, case-insensitively ("*.png",
// "Makefile"). Directories always pass; an empty pattern list accepts
// every file.
type FileFilter struct {
	Name     string
	Patterns []string
}

// FileEntry is one row of a listing: its name and whether it is a
// directory.
type FileEntry struct {
	Name string
	Dir  bool
}

// ChooserFiles is the filesystem a FileChooser browses: its directory
// listings, its existence checks and its home. List and Exists run off
// the loop goroutine and must touch no widget.
type ChooserFiles interface {
	// List lists dir.
	List(dir string) ([]FileEntry, error)
	// Exists reports whether path exists by returning nil.
	Exists(path string) error
	// Home is where browsing starts without a start directory.
	Home() string
}

// OSFiles is the local filesystem: listings hide dot files and put
// directories first, names compared case-insensitively; home is the
// HOME of Env, the root without one.
type OSFiles struct{ Env xdg.Env }

const maxChooserListings = 8

// chooserRowPadY is the room a listing row keeps around its text,
// chooserStatusStep how much smaller the status line reads,
// chooserGap the gap between the chooser's parts, chooserRowGap
// between a row's parts, chooserPlacesGap between place buttons and
// chooserIconPx a row's kind symbol, at scale 1.
const (
	chooserRowPadY    = 14
	chooserStatusStep = 2
	chooserGap        = 10
	chooserRowGap     = 8
	chooserPlacesGap  = 6
	chooserIconPx     = 16
)

// List implements ChooserFiles.
func (OSFiles) List(dir string) ([]FileEntry, error) {
	dirents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := make([]FileEntry, 0, len(dirents))
	for _, d := range dirents {
		if strings.HasPrefix(d.Name(), ".") {
			continue
		}
		entries = append(entries, FileEntry{Name: d.Name(), Dir: d.IsDir()})
	}
	slices.SortStableFunc(entries, func(a, b FileEntry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return entries, nil
}

// Exists implements ChooserFiles.
func (OSFiles) Exists(path string) error {
	_, err := os.Stat(path)
	return err
}

// Home implements ChooserFiles.
func (f OSFiles) Home() string {
	if home, ok := f.Env.Home(); ok {
		return home
	}
	return "/"
}

func runOffLoop(load, done func()) {
	l := currentLoop()
	if l == nil {
		load()
		done()
		return
	}
	go func() {
		load()
		l.invoke(done)
	}()
}

// FileChooserConfig is what a FileChooser browses and picks.
type FileChooserConfig struct {
	// Files is the filesystem browsed; required.
	Files ChooserFiles
	// Mode is what the chooser picks.
	Mode FileMode
	// StartDir is where browsing starts; empty starts at Files' home.
	StartDir string
	// Filters narrow the files shown: a nil or empty list accepts
	// everything, more than one shows a dropdown.
	Filters []FileFilter
}

// NewFileChooser returns a chooser browsing cfg.Files in cfg.Mode from
// cfg.StartDir. A nil Files panics.
func NewFileChooser(tf TextFace, cfg FileChooserConfig) *FileChooser {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewFileChooser", face)
	if cfg.Files == nil {
		panic("widget.NewFileChooser: nil Files")
	}
	mode, startDir, filters := cfg.Mode, cfg.StartDir, cfg.Filters
	if startDir == "" {
		startDir = cfg.Files.Home()
	}
	if len(filters) == 0 {
		filters = []FileFilter{{Name: Tr("All files")}}
	}
	c := &FileChooser{
		face: face, sizePx: sizePx, mode: mode,
		filters: filters, files: cfg.Files,
		dir: startDir,
	}
	th := Current()
	c.model = &chooserModel{face: face, sizePx: sizePx}
	c.list = NewList(c.model, int(sizePx)+th.Px(chooserRowPadY))
	c.list.AddClass(css.Card)
	switch mode {
	case FileModeOpenMultiple:
		c.list.SetSelectionMode(SelectionMultiple)
	case FileModeOpenFolder:
		c.list.SetSelectionMode(SelectionBrowse)
	}
	c.list.OnSelect = func(int) { c.syncFromSelection() }
	c.list.OnActivate = func(i int) { c.activate(i) }
	c.path = NewLabel(TextFace{Font: face, Px: sizePx}, "", 0)
	c.path.AddClass(css.DimLabel)
	c.status = NewLabel(TextFace{Font: face, Px: sizePx - th.PxF(chooserStatusStep)}, "", 0)
	c.status.AddClass(css.Accent)
	c.status.SetVisible(false)
	c.buildPlaces()
	c.column = NewBox(Column, th.Px(chooserGap), 0)
	c.column.Append(c.places, false)
	c.column.Append(c.path, false)
	c.column.Append(c.list, true)
	if mode == FileModeSave {
		c.name = NewEntry(TextFace{Font: face, Px: sizePx}, th.Text)
		nameRow := NewBox(Row, th.Px(chooserRowGap), 0)
		nameRow.Append(NewLabel(TextFace{Font: face, Px: sizePx}, Tr("Name:"), th.Text), false)
		nameRow.Append(c.name, true)
		c.column.Append(nameRow, false)
	}
	if len(filters) > 1 {
		names := make([]string, len(filters))
		for i, f := range filters {
			names[i] = f.Name
		}
		c.filterDrop = NewDropdown(TextFace{Font: face, Px: sizePx}, names, 0)
		c.filterDrop.OnSelect = func(i int) { c.setFilter(i) }
		filterRow := NewBox(Row, th.Px(chooserRowGap), 0)
		filterRow.Append(NewLabel(TextFace{Font: face, Px: sizePx}, Tr("Filter:"), th.Text), false)
		filterRow.Append(c.filterDrop, false)
		c.column.Append(filterRow, false)
	}
	c.column.Append(c.status, false)
	c.initComposite(c, c.column)
	c.navigate(startDir)
	return c
}

// SetSaveName pre-fills the save name row (save mode only).
func (c *FileChooser) SetSaveName(name string) {
	if c.name != nil {
		c.name.SetText(name)
	}
}

// ProbeExists checks off the loop whether path exists, as a save asks
// before replacing a file, and calls done on the loop with the answer.
func (c *FileChooser) ProbeExists(path string, done func(exists bool)) {
	files := c.files
	var err error
	runOffLoop(func() { err = files.Exists(path) }, func() { done(err == nil) })
}

// SetRecentsSource wires the recents view: paths lists the recent
// files (most recent first) and the Recent place appears; without it
// the picker is a plain browser. Like ChooserFiles, paths runs off the
// loop goroutine and must touch no widget.
func (c *FileChooser) SetRecentsSource(paths func() []string) {
	c.recents = paths
	c.buildPlaces()
	c.InvalidateLayout()
}

// Dir reports the directory being browsed ("" in the recents view).
func (c *FileChooser) Dir() string { return c.dir }

// Apply validates and applies the current selection: in open modes the
// selected files, in folder mode the selected or current directory, in
// save mode the name row joined onto the directory. It returns the
// absolute paths and reports whether the apply was valid; an invalid
// apply sets the status line instead.
func (c *FileChooser) Apply() ([]string, bool) {
	switch c.mode {
	case FileModeOpen:
		if i := c.list.Selected(); i >= 0 && !c.listing[i].Dir {
			if paths, ok := c.applyOne(i); ok {
				return paths, true
			}
			return nil, false
		}
		c.SetStatus(Tr("choose a file"))
	case FileModeOpenMultiple:
		picked := c.pickedFiles()
		if len(picked) > 0 {
			return picked, true
		}
		c.SetStatus(Tr("choose at least one file"))
	case FileModeOpenFolder:
		if i := c.list.Selected(); i >= 0 && c.listing[i].Dir {
			return []string{c.rowPath(i)}, true
		}
		if c.dir != "" {
			return []string{c.dir}, true
		}
		c.SetStatus(Tr("choose a folder"))
	case FileModeSave:
		if c.dir == "" {
			c.SetStatus(Tr("save needs a directory"))
			break
		}
		name := strings.TrimSpace(c.name.Text())
		if name == "" {
			c.SetStatus(Tr("enter a file name"))
			break
		}
		if strings.ContainsRune(name, '/') || strings.ContainsRune(name, os.PathSeparator) {
			c.SetStatus(Tr("the name cannot contain a path separator"))
			break
		}
		return []string{filepath.Join(c.dir, name)}, true
	}
	return nil, false
}

// pickedFiles collects the selected file rows of a multiple chooser.
func (c *FileChooser) pickedFiles() []string {
	var picked []string
	for _, i := range c.list.Selection() {
		if i >= 0 && i < len(c.listing) && !c.listing[i].Dir {
			picked = append(picked, c.rowPath(i))
		}
	}
	return picked
}

// climb moves one directory up, staying put at the filesystem root.
func (c *FileChooser) climb() {
	if c.dir == "" {
		return
	}
	c.navigate(filepath.Dir(c.dir))
}

// activate enters a directory row or applies a file row.
func (c *FileChooser) activate(i int) {
	if i < 0 || i >= len(c.listing) {
		return
	}
	if c.listing[i].Dir {
		if !c.inRecents {
			c.navigate(c.rowPath(i))
		}
		return
	}
	if c.mode == FileModeSave {
		c.name.SetText(c.listing[i].Name)
		c.list.Select(i)
		return
	}
	if c.mode == FileModeOpenFolder {
		return
	}
	if paths, ok := c.applyOne(i); ok {
		c.emitApply(paths)
	}
}

// applyOne validates a single file row against the active filter.
func (c *FileChooser) applyOne(i int) ([]string, bool) {
	if !c.passes(c.listing[i].Name) {
		c.SetStatus("\"" + c.listing[i].Name + "\" " + Tr("does not match") + " " + c.filters[c.filter].Name)
		return nil, false
	}
	return []string{c.rowPath(i)}, true
}

func (c *FileChooser) rowPath(i int) string {
	if c.inRecents {
		return c.recentAt[i]
	}
	return filepath.Join(c.dir, c.listing[i].Name)
}

// emitApply hands a valid result to the OnApply hook.
func (c *FileChooser) emitApply(paths []string) {
	c.SetStatus("")
	if c.OnApply != nil {
		c.OnApply(paths)
	}
}

// syncFromSelection mirrors a single-selection file pick into the save
// name row.
func (c *FileChooser) syncFromSelection() {
	if c.mode != FileModeSave {
		return
	}
	if i := c.list.Selected(); i >= 0 && i < len(c.listing) && !c.listing[i].Dir {
		c.name.SetText(c.listing[i].Name)
	}
}

// setFilter switches the active filter over the listing in hand.
func (c *FileChooser) setFilter(i int) {
	if i < 0 || i >= len(c.filters) {
		return
	}
	c.filter = i
	c.show()
}

// passes reports whether a file name matches the active filter.
func (c *FileChooser) passes(name string) bool {
	patterns := c.filters[c.filter].Patterns
	if len(patterns) == 0 {
		return true
	}
	folded := strings.ToLower(name)
	for _, p := range patterns {
		if ok, _ := filepath.Match(strings.ToLower(p), folded); ok {
			return true
		}
	}
	return false
}

// navigate browses dir ("" jumps to the recents view when a source is
// wired).
func (c *FileChooser) navigate(dir string) {
	c.dir = dir
	c.refresh()
}

// refresh clears the view and lists it anew off the loop.
func (c *FileChooser) refresh() {
	c.inRecents = c.dir == ""
	c.path.SetText(c.dirLabel())
	c.viewGen++
	c.all, c.recentAt = nil, nil
	c.show()
	c.SetStatus("")
	c.startListing()
}

func (c *FileChooser) startListing() {
	if c.listings == maxChooserListings {
		c.listingOwed = true
		return
	}
	c.listings++
	gen, dir, inRecents, files, recents := c.viewGen, c.dir, c.inRecents, c.files, c.recents
	var (
		entries []FileEntry
		paths   []string
		err     error
	)
	runOffLoop(func() {
		switch {
		case !inRecents:
			entries, err = files.List(dir)
		case recents != nil:
			paths = recents()
			entries = make([]FileEntry, len(paths))
			for i, p := range paths {
				entries[i].Name = filepath.Base(p)
			}
		}
	}, func() {
		c.listings--
		if gen == c.viewGen {
			c.all, c.recentAt = entries, paths
			c.show()
			c.showListingStatus(err, inRecents && recents == nil)
		}
		if c.listingOwed {
			c.listingOwed = false
			c.startListing()
		}
	})
}

func (c *FileChooser) showListingStatus(err error, noRecents bool) {
	switch {
	case err != nil:
		c.SetStatus(err.Error())
	case noRecents:
		c.SetStatus(Tr("no recent files"))
	}
}

func (c *FileChooser) show() {
	c.listing = c.listing[:0]
	for _, e := range c.all {
		if c.inRecents || e.Dir || c.passes(e.Name) {
			c.listing = append(c.listing, e)
		}
	}
	c.model.set(c.listing)
	c.list.Reset()
	c.InvalidateLayout()
}

// dirLabel titles the current view.
func (c *FileChooser) dirLabel() string {
	if c.inRecents {
		return Tr("Recent files")
	}
	return c.dir
}

// SetStatus shows the status line, or clears it, taking no room while
// it is empty.
func (c *FileChooser) SetStatus(text string) {
	c.status.SetText(text)
	c.status.SetVisible(text != "")
}

// buildPlaces rebuilds the place buttons for the wired sources into
// the places row, keeping the row's slot in the layout.
func (c *FileChooser) buildPlaces() {
	if c.places == nil {
		c.places = NewBox(Row, atScale(chooserPlacesGap), 0)
	} else {
		c.places.Clear()
	}
	c.places.Append(c.placeButton(Tr("Up"), c.climb), false)
	c.places.Append(c.placeButton(Tr("Home"), func() { c.navigate(c.files.Home()) }), false)
	c.places.Append(c.placeButton(Tr("Filesystem"), func() { c.navigate("/") }), false)
	if c.recents != nil {
		c.places.Append(c.placeButton(Tr("Recent"), func() { c.navigate("") }), false)
	}
}

// placeButton is a place button reading text, an outline button framed
// as the dialog's own buttons are, its frame on the column's edge.
func (c *FileChooser) placeButton(text string, onClick func()) *Button {
	b := NewButton(NewLabel(TextFace{Font: c.face, Px: c.sizePx}, text, Current().Text), 0, 0)
	b.AddClass(css.Outline, css.Small)
	b.OnClick = onClick
	return b
}

// chooserModel is the List model over the current listing; rows are
// a kind symbol, a folder or a file, then the name, built once per
// listing, directories marked with a trailing separator.
type chooserModel struct {
	face    render.Font
	sizePx  float64
	entries []FileEntry
	rows    []Widget
}

func (m *chooserModel) set(entries []FileEntry) {
	m.entries = entries
	m.rows = m.rows[:0]
}

// Len implements ListModel.
func (m *chooserModel) Len() int { return len(m.entries) }

// Row implements ListModel.
func (m *chooserModel) Row(i int) Widget {
	if i < 0 || i >= len(m.entries) {
		return nil
	}
	for len(m.rows) < i+1 {
		m.rows = append(m.rows, nil)
	}
	if m.rows[i] == nil {
		th := Current()
		name, kind := m.entries[i].Name, SymbolFile
		if m.entries[i].Dir {
			name, kind = name+string(filepath.Separator), SymbolFolder
		}
		row := NewBox(Row, th.Px(chooserRowGap), 0)
		inset := CardListRowInset()
		row.padding = render.Insets{Left: inset, Right: inset}
		row.AppendAligned(NewSymbol(kind, th.Px(chooserIconPx)), false, AlignCenter)
		row.AppendAligned(NewLabel(TextFace{Font: m.face, Px: m.sizePx}, name, th.Text), true, AlignCenter)
		m.rows[i] = row
	}
	return m.rows[i]
}
