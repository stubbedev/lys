package clipboard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/transfer"
)

// session is one shell run over the stores in dir: a fresh history and
// clipboard, as after `lysctl shell restart`.
func session(t *testing.T, dir string, persist bool) (*Clipboard, *fakeDevice) {
	t.Helper()
	pins, err := OpenPinnedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	stores := Stores{Pinned: pins}
	if persist {
		if stores.History, err = OpenHistoryStore(dir); err != nil {
			t.Fatal(err)
		}
	}
	h := defaultHistory(t)
	dev := &fakeDevice{}
	c := start(dev, func(fn func()) { fn() }, h, stores)
	t.Cleanup(c.Close)
	return c, dev
}

func copyIn(dev *fakeDevice, mime, data string) {
	offer := &fakeOffer{mimes: []string{mime}}
	dev.announce(offer)
	offer.finish(data)
}

// listed is every entry whose bytes can be read, as mime=bytes, pinned
// ones starred.
func listed(c *Clipboard) []string {
	snap := c.Entries()
	defer snap.Release()
	var out []string
	for _, e := range snap.Entries() {
		data, err := c.Read(e.ID)
		if err != nil {
			continue
		}
		s := fmt.Sprintf("%s=%s", e.Mime, data)
		if e.Pinned {
			s = "*" + s
		}
		out = append(out, s)
	}
	return out
}

func idOf(t *testing.T, c *Clipboard, data string) uint64 {
	t.Helper()
	snap := c.Entries()
	defer snap.Release()
	for _, e := range snap.Entries() {
		if got, err := c.Read(e.ID); err == nil && string(got) == data {
			return e.ID
		}
	}
	t.Fatalf("no entry holds %q", data)
	return 0
}

// labels is what a listing reads of every entry: its line, its paths, or
// its mime and size.
func labels(c *Clipboard) []string {
	snap := c.Entries()
	defer snap.Release()
	var out []string
	for _, e := range snap.Entries() {
		line, ok := e.Line(LineMax)
		switch {
		case ok:
		case e.Kind() == KindFiles:
			line = strings.Join(e.Paths(), ":")
		default:
			line = fmt.Sprintf("%s of %d bytes", e.Mime, e.Size())
		}
		out = append(out, line)
	}
	return out
}

// inMemory counts the entries whose bytes are in memory and those whose
// bytes are still only on disk.
func inMemory(c *Clipboard) (loaded, waiting int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	waiting = len(c.history.unloaded(func(*stored) bool { return true }))
	return c.history.Len() - waiting, waiting
}

func TestAPinnedEntrySurvivesARestartAndAnUnpinnedOneDoesNot(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	png := "\x89PNG\r\n\x1a\n\x00binary"
	copyIn(dev, mediatype.PNG, png)
	copyIn(dev, mediatype.UTF8Text, "gone after restart")
	if err := c.Pin(idOf(t, c, png)); err != nil {
		t.Fatal(err)
	}
	c.Close()

	c2, _ := session(t, dir, false)
	if got := listed(c2); !slices.Equal(got, []string{"*image/png=" + png}) {
		t.Fatalf("after restart: %q", got)
	}
}

func TestStartingReadsTheIndexButNoPayload(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	copyIn(dev, mediatype.UTF8Text, "pinned text")
	if err := c.Pin(idOf(t, c, "pinned text")); err != nil {
		t.Fatal(err)
	}
	c.Close()
	payload := filepath.Join(dir, pinnedDir, DigestOf([]byte("pinned text")).String())
	if err := os.Chmod(payload, 0); err != nil {
		t.Fatal(err)
	}

	c2, _ := session(t, dir, false)
	if loaded, waiting := inMemory(c2); loaded != 0 || waiting != 1 {
		t.Fatalf("%d entries wait for their bytes, want the pin", waiting)
	}
	if got := labels(c2); !slices.Equal(got, []string{"pinned text"}) {
		t.Fatalf("listing without the bytes: %q", got)
	}
	if got := listed(c2); len(got) != 0 {
		t.Fatalf("an unreadable payload was read: %q", got)
	}
	if err := os.Chmod(payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := listed(c2); !slices.Equal(got, []string{"*" + mediatype.UTF8Text + "=pinned text"}) {
		t.Fatalf("once readable: %q", got)
	}
}

func TestADamagedPinIsForgottenAndTheRestStillShow(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	copyIn(dev, mediatype.UTF8Text, "one")
	copyIn(dev, mediatype.UTF8Text, "two")
	for _, s := range []string{"one", "two"} {
		if err := c.Pin(idOf(t, c, s)); err != nil {
			t.Fatal(err)
		}
	}
	c.Close()
	if err := os.WriteFile(filepath.Join(dir, pinnedDir, DigestOf([]byte("one")).String()), []byte("bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	c2, _ := session(t, dir, false)
	if got := listed(c2); !slices.Equal(got, []string{"*" + mediatype.UTF8Text + "=two"}) {
		t.Fatalf("entries = %q", got)
	}
	if got := len(c2.pins.Records()); got != 1 {
		t.Errorf("the damaged pin is still in the index (%d records)", got)
	}
}

func TestASecretSelectionCannotBePinned(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	offer := &fakeOffer{mimes: []string{mediatype.UTF8Text, SensitiveMimes[0]}}
	dev.announce(offer)
	if offer.w != nil {
		offer.finish("hunter2")
	}
	if _, err := c.Put(SecretContent("hunter2")); err != nil {
		t.Fatal(err)
	}
	if got := listed(c); len(got) != 0 {
		t.Fatalf("a secret was remembered: %q", got)
	}
	if err := c.Pin(1); !errors.Is(err, ErrEntryGone) {
		t.Errorf("pinning: %v, want nothing to pin", err)
	}
	if got := c.pins.Records(); len(got) != 0 {
		t.Errorf("a secret reached the disk: %+v", got)
	}
}

func TestForgettingAPinRemovesItsFile(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	copyIn(dev, mediatype.UTF8Text, "pinned")
	id := idOf(t, c, "pinned")
	if err := c.Pin(id); err != nil {
		t.Fatal(err)
	}
	if !c.Forget(id) {
		t.Fatal("Forget missed the pin")
	}
	if got := dirNames(t, filepath.Join(dir, pinnedDir)); !slices.Equal(got, []string{storeIndex}) {
		t.Errorf("files = %v", got)
	}
}

func TestUnpinningRemovesTheEntryFromDisk(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	copyIn(dev, mediatype.UTF8Text, "pinned")
	id := idOf(t, c, "pinned")
	if err := c.Pin(id); err != nil {
		t.Fatal(err)
	}
	if err := c.Unpin(id); err != nil {
		t.Fatal(err)
	}
	if got := listed(c); !slices.Equal(got, []string{mediatype.UTF8Text + "=pinned"}) {
		t.Errorf("entries = %q", got)
	}
	if got := c.pins.Records(); len(got) != 0 {
		t.Errorf("records = %+v", got)
	}
}

func TestAPinThatCannotBeWrittenIsUndone(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	copyIn(dev, mediatype.UTF8Text, "pinned")
	id := idOf(t, c, "pinned")
	if err := os.Chmod(filepath.Join(dir, pinnedDir), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, pinnedDir), 0o700) })
	if err := c.Pin(id); err == nil {
		t.Fatal("a pin that could not be written succeeded")
	}
	if got := listed(c); !slices.Equal(got, []string{mediatype.UTF8Text + "=pinned"}) {
		t.Errorf("entries = %q, want the entry unpinned", got)
	}
}

func TestPinningNeedsAStore(t *testing.T) {
	c, dev := newTestClipboard(t, nil)
	copyIn(dev, mediatype.UTF8Text, "x")
	if c.CanPin() {
		t.Error("CanPin without a store")
	}
	if err := c.Pin(idOf(t, c, "x")); !errors.Is(err, ErrNoPinStore) {
		t.Errorf("pin: %v", err)
	}
}

// waitSaved waits for the persisted history's store to hold n records.
func waitSaved(t *testing.T, s *Store, n int) {
	t.Helper()
	waittest.Until(t, func() bool { return len(s.Records()) == n }, fmt.Sprintf("the saved history to hold %d records", n))
}

func TestAPersistedHistorySurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	copyIn(dev, mediatype.UTF8Text, "older")
	copyIn(dev, mediatype.UTF8Text, "newer")
	c.Close()

	c2, dev2 := session(t, dir, true)
	if got := listed(c2); !slices.Equal(got, []string{mediatype.UTF8Text + "=newer", mediatype.UTF8Text + "=older"}) {
		t.Fatalf("after restart: %q", got)
	}
	copyIn(dev2, mediatype.UTF8Text, "newest")
	waitSaved(t, c2.saver.store, 3)
}

func TestTurningPersistenceOffRemovesTheSavedHistory(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	copyIn(dev, mediatype.UTF8Text, "kept")
	store := c.saver.store
	waitSaved(t, store, 1)
	if err := c.SetPersist(nil); err != nil {
		t.Fatal(err)
	}
	if c.Persisting() {
		t.Error("still persisting")
	}
	if got := dirNames(t, filepath.Join(dir, historyDir)); !slices.Equal(got, []string{storeIndex}) {
		t.Errorf("files = %v, want only an empty index", got)
	}
	if got := listed(c); !slices.Equal(got, []string{mediatype.UTF8Text + "=kept"}) {
		t.Errorf("memory lost the entry: %q", got)
	}
	if err := c.SetPersist(store); err != nil {
		t.Fatal(err)
	}
	waitSaved(t, store, 1)
}

func TestWithoutPersistenceNothingUnpinnedIsWritten(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	copyIn(dev, mediatype.UTF8Text, "memory only")
	c.Close()
	if _, err := os.Stat(filepath.Join(dir, historyDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the history store exists: %v", err)
	}
	if got := mustStore(t, filepath.Join(dir, pinnedDir)).Records(); len(got) != 0 {
		t.Errorf("pinned records = %+v", got)
	}
}

// longFiles is a list of files too long for a head.
func longFiles() string {
	var list strings.Builder
	for i := range 300 {
		fmt.Fprintf(&list, "file:///tmp/some-directory/file-%d.txt\n", i)
	}
	return list.String()
}

// A listing after a restart says what it said before, without reading any
// entry's bytes in; reading, copying and pinning one reads that one.
func TestListingAfterARestartLeavesTheBytesOnDisk(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	long := "  first\nsecond " + strings.Repeat("wörd\t", 1<<18)
	copyIn(dev, mediatype.UTF8Text, long)
	copyIn(dev, mediatype.UTF8Text, "short\n\ttext")
	copyIn(dev, mediatype.UTF8Text, "not text \xff")
	copyIn(dev, URIListMime, "file:///tmp/a%20b.png\nfile:///tmp/c\n")
	copyIn(dev, mediatype.PNG, strings.Repeat("\x89PNG", 1<<19))
	copyIn(dev, mediatype.PDF, "%PDF")
	if err := c.Pin(idOf(t, c, "%PDF")); err != nil {
		t.Fatal(err)
	}
	before := labels(c)
	c.Close()

	c2, dev2 := session(t, dir, true)
	if got := labels(c2); !slices.Equal(got, before) {
		t.Errorf("after a restart: %.200q, want %.200q", got, before)
	}
	if loaded, waiting := inMemory(c2); loaded != 0 || waiting != len(before) {
		t.Fatalf("a listing read %d entries in, %d wait", loaded, waiting)
	}
	snap := c2.Entries()
	defer snap.Release()
	oldest := snap.Entries()[len(before)-1]
	if got, err := c2.Read(oldest.ID); err != nil || string(got) != long {
		t.Fatalf("reading the long text: %d bytes, %v, want %d", len(got), err, len(long))
	}
	if loaded, _ := inMemory(c2); loaded != 1 {
		t.Errorf("reading one entry left %d in memory", loaded)
	}
	if !c2.Copy(snap.Entries()[1].ID) {
		t.Fatal("copying a restored image failed")
	}
	if got := dev2.claims[0].paste(t, mediatype.PNG); got != strings.Repeat("\x89PNG", 1<<19) {
		t.Errorf("the image pastes as %d bytes", len(got))
	}
}

// An entry a head cannot tell, and one an older version stored without a
// head, is read in to be listed, once: what it told is stored.
func TestAnEntryWithoutAHeadIsReadToBeListed(t *testing.T) {
	zalgo := strings.Repeat("a"+strings.Repeat("\u0301", 100), 2*LineMax)
	for _, tc := range []struct {
		name, mime, data string
		headless         bool
		loadsAgain       int
	}{
		{"a long list of files", URIListMime, longFiles(), false, 1},
		{"a line of long characters", mediatype.UTF8Text, zalgo, false, 1},
		{"a text of an older version", mediatype.UTF8Text, "older", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			c, dev := session(t, dir, true)
			copyIn(dev, tc.mime, tc.data)
			want := labels(c)
			c.Close()
			index := filepath.Join(dir, historyDir, storeIndex)
			if tc.headless {
				dropHeads(t, index)
			}
			for i, loads := range []int{1, tc.loadsAgain} {
				again, _ := session(t, dir, true)
				if got := labels(again); !slices.Equal(got, want) {
					t.Errorf("session %d lists %.100q, want %.100q", i, got, want)
				}
				if loaded, _ := inMemory(again); loaded != loads {
					t.Errorf("session %d read %d entries to list them, want %d", i, loaded, loads)
				}
				again.Close()
			}
		})
	}
}

// dropHeads rewrites the index as it was before records had heads.
func dropHeads(t *testing.T, index string) {
	t.Helper()
	b, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	var old strings.Builder
	for line := range strings.Lines(string(b)) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		old.WriteString(strings.Join(fields[:3], "\t") + "\n")
	}
	if err := os.WriteFile(index, []byte(old.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestADamagedEntryIsListedUntilItIsRead(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	copyIn(dev, mediatype.UTF8Text, "damaged")
	copyIn(dev, mediatype.UTF8Text, "missing")
	copyIn(dev, mediatype.UTF8Text, "whole")
	c.Close()
	payload := func(data string) string { return filepath.Join(dir, historyDir, DigestOf([]byte(data)).String()) }
	if err := os.WriteFile(payload("damaged"), []byte("damagex"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(payload("missing")); err != nil {
		t.Fatal(err)
	}

	c2, _ := session(t, dir, true)
	if got := labels(c2); !slices.Equal(got, []string{"whole", "damaged"}) {
		t.Fatalf("listed %q", got)
	}
	snap := c2.Entries()
	damaged := snap.Entries()[1].ID
	snap.Release()
	if c2.Copy(damaged) {
		t.Error("damaged bytes were put on the clipboard")
	}
	if _, err := c2.Read(damaged); !errors.Is(err, ErrEntryGone) {
		t.Errorf("reading it: %v, want ErrEntryGone", err)
	}
	if got := labels(c2); !slices.Equal(got, []string{"whole"}) {
		t.Errorf("once read, listed %q", got)
	}
}

// Turning persistence off removes the store, so what a listing showed of
// it is read in first and stays; what was never shown goes with it.
func TestTurningPersistenceOffKeepsWhatWasListed(t *testing.T) {
	for _, tc := range []struct {
		name string
		list bool
		want []string
	}{
		{"listed", true, []string{mediatype.UTF8Text + "=kept"}},
		{"never listed", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			c, dev := session(t, dir, true)
			copyIn(dev, mediatype.UTF8Text, "kept")
			c.Close()
			c2, _ := session(t, dir, true)
			if tc.list {
				labels(c2)
			}
			if err := c2.SetPersist(nil); err != nil {
				t.Fatal(err)
			}
			if got := listed(c2); !slices.Equal(got, tc.want) {
				t.Errorf("entries = %q, want %q", got, tc.want)
			}
			if got := dirNames(t, filepath.Join(dir, historyDir)); !slices.Equal(got, []string{storeIndex}) {
				t.Errorf("files = %v, want only an empty index", got)
			}
		})
	}
}

func TestUnpinningARestoredEntryKeepsItsBytes(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	copyIn(dev, mediatype.UTF8Text, "pinned")
	if err := c.Pin(idOf(t, c, "pinned")); err != nil {
		t.Fatal(err)
	}
	c.Close()
	c2, _ := session(t, dir, false)
	snap := c2.Entries()
	id := snap.Entries()[0].ID
	snap.Release()
	if err := c2.Unpin(id); err != nil {
		t.Fatal(err)
	}
	if got := listed(c2); !slices.Equal(got, []string{mediatype.UTF8Text + "=pinned"}) {
		t.Errorf("entries = %q", got)
	}
	if got := dirNames(t, filepath.Join(dir, pinnedDir)); !slices.Equal(got, []string{storeIndex}) {
		t.Errorf("the pinned store keeps %v", got)
	}
}

// A secret selection reaches neither store, its text in no index either.
func TestASecretReachesNoFile(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	copyIn(dev, mediatype.UTF8Text, "open")
	offer := &fakeOffer{mimes: []string{mediatype.UTF8Text, SensitiveMimes[0]}}
	dev.announce(offer)
	if offer.w != nil {
		offer.finish("hunter2")
	}
	if _, err := c.Put(SecretContent("hunter2")); err != nil {
		t.Fatal(err)
	}
	c.Close()
	index, err := os.ReadFile(filepath.Join(dir, historyDir, storeIndex))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "open") || strings.Contains(string(index), "hunter2") {
		t.Errorf("the index holds %q", index)
	}

	c2, _ := session(t, dir, true)
	if !c2.Forget(idOf(t, c2, "open")) {
		t.Fatal("the restored entry is not there to forget")
	}
	c2.Close()
	if index, err = os.ReadFile(filepath.Join(dir, historyDir, storeIndex)); err != nil || len(index) != 0 {
		t.Errorf("a forgotten entry stays in the index: %q, %v", index, err)
	}
}

const retractedCopy = "\x89PNG secret"

// putCopy puts retractedCopy on the clipboard as an app does, and returns
// what takes it back.
func putCopy(t *testing.T, c *Clipboard) (retract func()) {
	t.Helper()
	retract, err := c.Put(transfer.Bytes(mediatype.PNG, []byte(retractedCopy)))
	if err != nil {
		t.Fatal(err)
	}
	return retract
}

// waitLocked waits for cond, which reads c, to hold.
func waitLocked(t *testing.T, c *Clipboard, what string, cond func() bool) {
	t.Helper()
	waittest.Until(t, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return cond()
	}, what)
}

// wantOnlySaved lets the saver finish what it was woken for and stops it,
// with none of the saving Close does, then wants data alone on disk.
func wantOnlySaved(t *testing.T, dir string, c *Clipboard, data string) {
	t.Helper()
	c.stopSaver()
	want := DigestOf([]byte(data)).String()
	if got := dirNames(t, filepath.Join(dir, historyDir)); !slices.Equal(got, []string{want, storeIndex}) {
		t.Errorf("files = %v, want the bytes of %q and the index", got, data)
	}
	var stored []string
	for _, r := range mustStore(t, filepath.Join(dir, historyDir)).Records() {
		stored = append(stored, r.Digest.String())
	}
	if !slices.Equal(stored, []string{want}) {
		t.Errorf("records = %v, want only %q", stored, data)
	}
}

func TestARetractedCopyLeavesTheSavedHistory(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	copyIn(dev, mediatype.UTF8Text, "kept")
	retract := putCopy(t, c)
	waitSaved(t, c.saver.store, 2)
	retract()
	wantOnlySaved(t, dir, c, "kept")
}

func TestACopyRetractedWhileASaveHoldsItLeavesTheSavedHistory(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	copyIn(dev, mediatype.UTF8Text, "kept")
	waitSaved(t, c.saver.store, 1)
	func() {
		c.saver.store.mu.Lock()
		defer c.saver.store.mu.Unlock()
		retract := putCopy(t, c)
		waitLocked(t, c, "a save to hold the copy", func() bool { return c.history.entries[0].p.refs.Load() > 1 })
		retract()
	}()
	wantOnlySaved(t, dir, c, "kept")
}

func TestACopyRetractedBeforeItIsRecordedIsNeverSaved(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	slow := &fakeOffer{mimes: []string{mediatype.UTF8Text}}
	dev.announce(slow)
	putCopy(t, c)()
	slow.finish("kept")
	wantOnlySaved(t, dir, c, "kept")
}

func TestARetractedCopyLeavesThePinnedStore(t *testing.T) {
	dir := t.TempDir()
	c, _ := session(t, dir, false)
	retract := putCopy(t, c)
	if err := c.Pin(idOf(t, c, retractedCopy)); err != nil {
		t.Fatal(err)
	}
	retract()
	if got := dirNames(t, filepath.Join(dir, pinnedDir)); !slices.Equal(got, []string{storeIndex}) {
		t.Errorf("files = %v, want only an empty index", got)
	}
	if got := mustStore(t, filepath.Join(dir, pinnedDir)).Records(); len(got) != 0 {
		t.Errorf("records = %+v", got)
	}
}

// Forgetting an entry ticks once, which is what wakes the saver; one
// already gone, not at all.
func TestForgettingWhatIsGoneSavesNothing(t *testing.T) {
	c, _ := newTestClipboard(t, nil)
	putCopy(t, c)
	id := idOf(t, c, retractedCopy)
	ticks, stop := c.Changes()
	defer stop()
	for i, want := range []int{1, 0} {
		c.Forget(id)
		if got := len(ticks); got != want {
			t.Errorf("forgetting it %d times ticked %d times, want %d", i+1, got, want)
		}
		for len(ticks) > 0 {
			<-ticks
		}
	}
}

// The same content copied twice is one entry, which stays, on disk too,
// until each copy of it was taken back.
func TestARetractLeavesTheSameContentCopiedElsewhere(t *testing.T) {
	elsewhere := func(_ *testing.T, _ *Clipboard, dev *fakeDevice) (retract func()) {
		copyIn(dev, mediatype.PNG, retractedCopy)
		return func() {}
	}
	put := func(t *testing.T, c *Clipboard, _ *fakeDevice) (retract func()) { return putCopy(t, c) }
	for _, tc := range []struct {
		name          string
		first, second func(*testing.T, *Clipboard, *fakeDevice) (retract func())
		stays         bool
	}{
		{"copied elsewhere afterwards", put, elsewhere, true},
		{"copied elsewhere before", elsewhere, put, true},
		{"put twice", put, put, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			c, dev := session(t, dir, true)
			copyIn(dev, mediatype.UTF8Text, "kept")
			first, second := tc.first(t, c, dev), tc.second(t, c, dev)
			first()
			first()
			if got := len(listed(c)); got != 2 {
				t.Errorf("%d entries with one of two copies taken back, want both", got)
			}
			second()
			if !tc.stays {
				wantOnlySaved(t, dir, c, "kept")
				return
			}
			c.Close()
			if got := len(mustStore(t, filepath.Join(dir, historyDir)).Records()); got != 2 {
				t.Errorf("%d entries saved, want the one copied elsewhere too", got)
			}
		})
	}
}

func TestARetractLeavesTheSameContentSavedBefore(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, true)
	copyIn(dev, mediatype.PNG, retractedCopy)
	c.Close()
	c2, _ := session(t, dir, true)
	putCopy(t, c2)()
	wantOnlySaved(t, dir, c2, retractedCopy)
}

// A copy taken back leaves the disk at any point of the shell's end.
func TestARetractAsTheShellEndsLeavesTheSavedHistory(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(t *testing.T, c *Clipboard, retract func())
	}{
		{"once the loop ended", func(_ *testing.T, c *Clipboard, retract func()) {
			c.invoke = func(func()) {}
			retract()
			c.Close()
		}},
		{"while the last save runs", func(t *testing.T, c *Clipboard, retract func()) {
			store := c.saver.store
			var ending sync.WaitGroup
			store.mu.Lock()
			ending.Go(c.Close)
			waitLocked(t, c, "the last save to hold the copy", func() bool {
				return c.closed && c.history.entries[0].p.refs.Load() > 1
			})
			ending.Go(retract)
			waitLocked(t, c, "the copy to leave the history", func() bool { return c.history.Len() == 1 })
			store.mu.Unlock()
			ending.Wait()
		}},
		{"once closed", func(_ *testing.T, c *Clipboard, retract func()) {
			c.Close()
			retract()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			c, dev := session(t, dir, true)
			copyIn(dev, mediatype.UTF8Text, "kept")
			retract := putCopy(t, c)
			waitSaved(t, c.saver.store, 2)
			tc.end(t, c, retract)
			wantOnlySaved(t, dir, c, "kept")
			if got := live(c.history); got != 0 {
				t.Errorf("%d allocations left once closed", got)
			}
		})
	}
}

func TestAPinnedCopyRetractedOnceClosedLeavesThePinnedStore(t *testing.T) {
	dir := t.TempDir()
	c, dev := session(t, dir, false)
	copyIn(dev, mediatype.UTF8Text, "pinned")
	retract := putCopy(t, c)
	for _, data := range []string{"pinned", retractedCopy} {
		if err := c.Pin(idOf(t, c, data)); err != nil {
			t.Fatal(err)
		}
	}
	c.Close()
	retract()
	if got := mustStore(t, filepath.Join(dir, pinnedDir)).Records(); len(got) != 1 || got[0].Digest != DigestOf([]byte("pinned")) {
		t.Errorf("records = %+v, want the other pin alone", got)
	}
}
