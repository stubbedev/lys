package clipboard

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/service/clipboard/historybudget"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/transfer"
)

func entry(mime, data string) content { return content{mime: mime, data: []byte(data)} }

// mustHistory is a history that, once the test ends, is closed and
// must have freed every entry.
func mustHistory(t *testing.T, capacity, maxBytes, budget int) *History {
	t.Helper()
	h, err := NewHistory(capacity, maxBytes, budget, budget)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		h.Close()
		if st := h.mem.Stats(); st.Live != 0 || st.Bytes != 0 {
			t.Errorf("closed history left %d allocations of %d bytes", st.Live, st.Bytes)
		}
	})
	return h
}

func defaultHistory(t *testing.T) *History {
	t.Helper()
	return mustHistory(t, DefaultCapacity, historybudget.MaxEntryBytes, historybudget.DefaultBudget().Bytes())
}

// push remembers data, failing the test on an error.
func push(t *testing.T, h *History, mime string, data []byte) (uint64, bool) {
	t.Helper()
	id, ok, err := h.Push(mime, data)
	if err != nil {
		t.Fatalf("push %d bytes of %s: %v", len(data), mime, err)
	}
	return id, ok
}

func texts(h *History) []string {
	snap := h.Entries()
	defer snap.Release()
	var out []string
	for _, e := range snap.Entries() {
		if s, ok := e.Text(); ok {
			out = append(out, s)
		}
	}
	return out
}

func TestNewestSelectionComesFirst(t *testing.T) {
	h := defaultHistory(t)
	if _, ok := push(t, h, mediatype.UTF8Text, []byte("one")); !ok {
		t.Fatal("refused")
	}
	push(t, h, mediatype.UTF8Text, []byte("two"))

	if got := texts(h); !slices.Equal(got, []string{"two", "one"}) {
		t.Fatalf("entries = %v", got)
	}
}

func TestRecopyingMovesTheEntryWithoutDuplicatingIt(t *testing.T) {
	h := defaultHistory(t)
	first, _ := push(t, h, mediatype.UTF8Text, []byte("one"))
	push(t, h, mediatype.UTF8Text, []byte("two"))
	push(t, h, mediatype.UTF8Text, []byte("three"))

	again, ok := push(t, h, mediatype.UTF8Text, []byte("one"))

	if !ok || again != first {
		t.Fatalf("recopy id = %d, want %d", again, first)
	}
	if got := texts(h); !slices.Equal(got, []string{"one", "three", "two"}) {
		t.Fatalf("entries = %v", got)
	}
}

func TestTheSameBytesUnderADifferentMimeIsADifferentEntry(t *testing.T) {
	h := defaultHistory(t)
	push(t, h, mediatype.UTF8Text, []byte("data"))
	push(t, h, mediatype.PNG, []byte("data"))

	if h.Len() != 2 {
		t.Fatalf("len = %d, want 2", h.Len())
	}
}

func TestTheOldestEntryFallsOffTheEnd(t *testing.T) {
	h := mustHistory(t, 2, historybudget.MaxEntryBytes, historybudget.MaxEntryBytes)
	push(t, h, mediatype.UTF8Text, []byte("one"))
	push(t, h, mediatype.UTF8Text, []byte("two"))
	push(t, h, mediatype.UTF8Text, []byte("three"))

	if got := texts(h); !slices.Equal(got, []string{"three", "two"}) {
		t.Fatalf("entries = %v", got)
	}
}

func TestSelectionsNotWorthRememberingAreRefused(t *testing.T) {
	h := mustHistory(t, 4, 8, 16)

	for _, data := range []string{"", "   \n\t ", "123456789"} {
		if _, ok := push(t, h, mediatype.UTF8Text, []byte(data)); ok {
			t.Errorf("%q was remembered", data)
		}
	}
	if h.Len() != 0 {
		t.Fatal("a refused selection was stored")
	}
	// Exactly at the cap is fine, and whitespace-looking binary is
	// content rather than a stray drag.
	if _, ok := push(t, h, mediatype.UTF8Text, []byte("12345678")); !ok {
		t.Error("a selection exactly at the cap was refused")
	}
	if _, ok := push(t, h, mediatype.PNG, []byte("  \n  ")); !ok {
		t.Error("whitespace-looking binary was refused")
	}
	if h.Len() != 2 {
		t.Fatalf("len = %d, want 2", h.Len())
	}
}

func TestAZeroCapacityHistoryRemembersNothing(t *testing.T) {
	h := mustHistory(t, 0, historybudget.MaxEntryBytes, historybudget.MaxEntryBytes)

	if _, ok := push(t, h, mediatype.UTF8Text, []byte("one")); ok || h.Len() != 0 {
		t.Fatal("a zero-capacity history remembered something")
	}
}

func TestNegativeBoundsAreAnError(t *testing.T) {
	if _, err := NewHistory(-1, 8, 8, 8); err == nil {
		t.Error("negative capacity accepted")
	}
	if _, err := NewHistory(8, -1, 8, 8); err == nil {
		t.Error("negative entry size accepted")
	}
}

func TestAnAgedOutOrRemovedIDResolvesToNothing(t *testing.T) {
	h := mustHistory(t, 1, historybudget.MaxEntryBytes, historybudget.MaxEntryBytes)
	old, _ := push(t, h, mediatype.UTF8Text, []byte("one"))
	current, _ := push(t, h, mediatype.UTF8Text, []byte("two"))

	if _, _, err := h.hold(old); !errors.Is(err, ErrEntryGone) {
		t.Errorf("an aged-out id: %v, want ErrEntryGone", err)
	}
	if _, _, err := h.hold(^uint64(0)); !errors.Is(err, ErrEntryGone) {
		t.Errorf("an unknown id: %v, want ErrEntryGone", err)
	}
	mime, p, err := h.hold(current)
	if err != nil || mime != mediatype.UTF8Text || string(p.bytes()) != "two" {
		t.Fatalf("current id = %q, %v", mime, err)
	}
	p.release()
	if !h.Remove(current) || h.Remove(current) {
		t.Error("Remove did not report presence exactly once")
	}
	if h.Len() != 0 {
		t.Fatal("history not empty")
	}
}

func TestClearingForgetsEveryEntry(t *testing.T) {
	h := defaultHistory(t)
	push(t, h, mediatype.UTF8Text, []byte("one"))
	push(t, h, mediatype.UTF8Text, []byte("two"))

	h.ClearUnpinned()

	if h.Len() != 0 || len(texts(h)) != 0 {
		t.Fatal("clearing left entries")
	}
	// Ids keep counting: a row drawn before the clear cannot name a
	// selection made after it.
	id, _ := push(t, h, mediatype.UTF8Text, []byte("three"))
	if id != 3 {
		t.Fatalf("id after clear = %d, want 3", id)
	}
}

func TestEntriesIsASnapshot(t *testing.T) {
	h := defaultHistory(t)
	push(t, h, mediatype.UTF8Text, []byte("one"))
	snap := h.Entries()
	defer snap.Release()

	push(t, h, mediatype.UTF8Text, []byte("two"))

	if len(snap.Entries()) != 1 {
		t.Fatal("a snapshot changed under a later push")
	}
}

func TestAPasswordManagerHintKeepsTheSecretOut(t *testing.T) {
	if !IsSensitive([]string{mediatype.UTF8Text, "x-kde-passwordManagerHint"}) {
		t.Error("the KDE hint was not honoured")
	}
	// The ordinary case must not be swept up with it.
	if IsSensitive([]string{mediatype.UTF8Text, mediatype.HTML}) || IsSensitive(nil) {
		t.Error("an ordinary selection read as sensitive")
	}
}

func best(t *testing.T, mimes ...string) string {
	t.Helper()
	m, ok := BestMime(mimes)
	if !ok {
		t.Fatalf("BestMime(%v) found nothing", mimes)
	}
	return m
}

func TestFilesBeatTheFilenameTextOfferedAlongsideThem(t *testing.T) {
	// What a file manager actually offers when you copy one file.
	if got := best(t, mediatype.UTF8Text, mediatype.Text, URIListMime, mediatype.HTML); got != URIListMime {
		t.Fatalf("best = %q", got)
	}
}

func TestAnImageBeatsTextButFilesBeatAnImage(t *testing.T) {
	if got := best(t, mediatype.Text, mediatype.PNG); got != mediatype.PNG {
		t.Errorf("best = %q", got)
	}
	if got := best(t, mediatype.PNG, URIListMime); got != URIListMime {
		t.Errorf("best = %q", got)
	}
}

func TestUTF8TextIsPreferredOverTheOlderFlavours(t *testing.T) {
	if got := best(t, "STRING", "TEXT", mediatype.UTF8Text); got != mediatype.UTF8Text {
		t.Errorf("best = %q", got)
	}
	if got := best(t, "STRING", "TEXT", "COMPOUND_TEXT"); got != "COMPOUND_TEXT" {
		t.Errorf("best = %q, want the first of them lys-ui reads", got)
	}
	if got := best(t, "STRING"); got != "STRING" {
		t.Errorf("best = %q", got)
	}
	if got := best(t, "application/x-thing", mediatype.HTML); got != mediatype.HTML {
		t.Errorf("an unlisted text/ mime lost to a non-text one: %q", got)
	}
}

func TestAnUnknownSelectionIsStillKeptAndNothingOfferedIsNone(t *testing.T) {
	if got := best(t, "application/x-thing"); got != "application/x-thing" {
		t.Errorf("best = %q", got)
	}
	if _, ok := BestMime(nil); ok {
		t.Error("nothing offered still picked a mime")
	}
}

func TestKindsComeFromTheMime(t *testing.T) {
	cases := map[Kind]content{
		KindText:  entry(mediatype.UTF8Text, "hi"),
		KindFiles: entry(URIListMime, "file:///a"),
		KindImage: entry(mediatype.PNG, "\x89PNG"),
		KindOther: entry(mediatype.PDF, "%PDF"),
	}
	for want, e := range cases {
		if got := kindOf(e.mime); got != want {
			t.Errorf("%s: kind = %v, want %v", e.mime, got, want)
		}
	}
	if got := kindOf(mediatype.HTML); got != KindText {
		t.Errorf("text/html kind = %v", got)
	}
}

func TestOnlyAShortTextIsReadWhole(t *testing.T) {
	short, long := strings.Repeat("a", HeadBytes), strings.Repeat("a", HeadBytes+1)
	for _, tc := range []struct {
		mime, data string
		whole      bool
	}{
		{mediatype.UTF8Text, "  two\n lines ", true},
		{mediatype.UTF8Text, short, true},
		{mediatype.UTF8Text, long, false},
		{mediatype.PNG, "hi", false},
		{URIListMime, "file:///a", false},
	} {
		h := defaultHistory(t)
		push(t, h, tc.mime, []byte(tc.data))
		snap := h.Entries()
		got, whole := snap.Entries()[0].Text()
		snap.Release()
		if whole != tc.whole || whole && got != tc.data {
			t.Errorf("%d bytes of %s: %q, %v", len(tc.data), tc.mime, got, whole)
		}
	}
}

// lineTexts are texts a line is made of: whitespace of every kind and
// place, characters of many code points, a cut inside each, and bytes
// that are no text.
func lineTexts() []string {
	family, accented := "👨‍👩‍👧‍👦", "e\u0301"
	return []string{
		"", " ", "\n\t ", "a", " a ", "a b", "a\u00a0\u2003b\u0085c", "\r\nfirst\r\n\r\nsecond\r\n",
		"\xff\xfe", "a\xffb", strings.Repeat("a", 5000) + "\xff",
		strings.Repeat("word ", 40), strings.Repeat(family, 12), strings.Repeat(family+" ", 12),
		strings.Repeat(accented, 30), strings.Repeat("🇩🇰", 9), "🇩🇰🇩🇰🇩" + strings.Repeat(" 🇰", 9),
		"a" + strings.Repeat("\u0301", 200) + "b", strings.Repeat("a\n\n\n\n\n\n", 30), "a…", "ab…c",
		"a" + strings.Repeat(" ", 9000) + "b" + strings.Repeat("\n", 9000),
	}
}

// A line reads only as much of a text as it shows, and says what folding
// the whole text and cutting it would.
func TestALineIsTheWholeTextFoldedAndCut(t *testing.T) {
	for _, s := range lineTexts() {
		whole := s
		if !utf8.ValidString(s) {
			whole = ""
		}
		for _, maxChars := range []int{-1, 0, 1, 2, 3, 4, 5, 8, 9, 10, 11, 12, 13, 30, 160, LineMax} {
			want := text.Ellipsize(strings.Join(strings.Fields(whole), " "), maxChars)
			if got, ok := entry(mediatype.UTF8Text, s).line(maxChars); !ok || got != want {
				t.Errorf("line(%d) of %.40q = %q, %v, want %q", maxChars, s, got, ok, want)
			}
		}
	}
}

// The line of the largest entry costs what the line of a short one does,
// and remembering a selection allocates nothing that grows with it: its
// bytes are off the heap.
func TestALargeTextCostsWhatAShortOneDoes(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	line := func(size int) uint64 {
		h := defaultHistory(t)
		push(t, h, mediatype.UTF8Text, []byte(strings.Repeat("word ", size/5)))
		snap := h.Entries()
		defer snap.Release()
		e := snap.Entries()[0]
		return testbuild.Allocated(func() { e.Line(LineMax) }).Bytes
	}
	// Twice the short text fills the line, so both are cut.
	if short, long := line(2*LineMax), line(historybudget.MaxEntryBytes); long > short {
		t.Errorf("the line of the largest text allocates %d bytes, of a short one %d", long, short)
	}

	h := defaultHistory(t)
	data := []byte(strings.Repeat("a", historybudget.MaxEntryBytes))
	if got := testbuild.Allocated(func() { push(t, h, mediatype.UTF8Text, data) }).Bytes; got > 4096 {
		t.Errorf("remembering %d bytes allocates %d on the heap", len(data), got)
	}
}

func TestURIListYieldsDecodedPaths(t *testing.T) {
	list := entry(URIListMime, "# a comment\r\nfile:///home/me/my%20photo.png\r\nfile:///tmp/notes.txt\r\n")

	if got := list.paths(); !slices.Equal(got, []string{"/home/me/my photo.png", "/tmp/notes.txt"}) {
		t.Fatalf("paths = %v", got)
	}
}

func TestANonFileURIAndANonListEntryYieldNoPaths(t *testing.T) {
	// Only file:// URIs name something on disk.
	if got := entry(URIListMime, "https://example.com/a\n").paths(); len(got) != 0 {
		t.Errorf("paths = %v", got)
	}
	// A file on another host is not on this disk, wherever its path points.
	if got := entry(URIListMime, "file://otherhost/etc/passwd\nfile://localhost/tmp/a\n").paths(); !slices.Equal(got, []string{"/tmp/a"}) {
		t.Errorf("paths = %v, want only the local file", got)
	}
	// Text that happens to look like one is still text.
	if got := entry(mediatype.UTF8Text, "file:///tmp/a").paths(); len(got) != 0 {
		t.Errorf("paths = %v", got)
	}
}

func TestAStrayPercentInANameSurvivesDecoding(t *testing.T) {
	list := entry(URIListMime, "file:///tmp/100%25.txt\nfile:///tmp/50%off.txt\nfile:///tmp/end%\nfile:///tmp/end%a\n")

	want := []string{"/tmp/100%.txt", "/tmp/50%off.txt", "/tmp/end%", "/tmp/end%a"}
	if got := list.paths(); !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

func TestTextFoldsOntoOneLine(t *testing.T) {
	text := entry(mediatype.UTF8Text, "  fn main() {\n    println!(\"hi\");\n}  ")

	if got, ok := text.line(80); !ok || got != `fn main() { println!("hi"); }` {
		t.Fatalf("line = %q, %v", got, ok)
	}
}

func TestALineIsCutOnACharacterBoundary(t *testing.T) {
	text := entry(mediatype.UTF8Text, strings.Repeat("é", 40))

	got, _ := text.line(10)

	if utf8.RuneCountInString(got) != 10 || !strings.HasSuffix(got, "…") {
		t.Fatalf("line = %q", got)
	}
	if got, _ := entry(mediatype.UTF8Text, "short").line(10); got != "short" {
		t.Fatalf("a short line was cut: %q", got)
	}
}

// A copied line is cut between the characters a reader sees: a family
// emoji, a flag and an accented letter written with a combining mark
// stay whole at the cut, never split into their code points.
func TestALineIsCutBetweenWholeCharacters(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"ab👨‍👩‍👧‍👦cdef", "ab👨‍👩‍👧‍👦…"},
		{"ab🇩🇰cdef", "ab🇩🇰…"},
		{"abe\u0301cdef", "abe\u0301…"},
	} {
		if got, _ := entry(mediatype.UTF8Text, tc.text).line(4); got != tc.want {
			t.Errorf("line(4) of %q = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestOnlyTextHasALine(t *testing.T) {
	for _, e := range []content{
		entry(URIListMime, "file:///tmp/notes.txt\n"),
		{mime: mediatype.PNG, data: make([]byte, 2048)},
		entry(mediatype.PDF, "%PDF"),
	} {
		if got, ok := e.line(80); ok || got != "" {
			t.Errorf("%s line = %q, %v, want none: its caller labels it", e.mime, got, ok)
		}
	}
}

func TestTextIsOfferedUnderEveryTextFlavourOnce(t *testing.T) {
	mimes := offerMimes(mediatype.UTF8Text)

	if mimes[0] != mediatype.UTF8Text || !slices.Contains(mimes, "STRING") {
		t.Fatalf("mimes = %v", mimes)
	}
	// The entry's own mime is in transfer.TextMimes too, and must not be
	// offered twice — a duplicate offer is a protocol error for some
	// compositors.
	if len(mimes) != len(transfer.TextMimes()) {
		t.Fatalf("mimes = %v, want each text flavour once", mimes)
	}
}

func TestNonTextIsOfferedOnlyAsItself(t *testing.T) {
	if got := offerMimes(mediatype.PNG); !slices.Equal(got, []string{mediatype.PNG}) {
		t.Errorf("png offered as %v", got)
	}
	if got := offerMimes(URIListMime); !slices.Equal(got, []string{URIListMime}) {
		t.Errorf("uri-list offered as %v", got)
	}
}

func TestATextMimeOutsideTheKnownListStillLeadsItsOwnOffer(t *testing.T) {
	mimes := offerMimes(mediatype.HTML)

	if mimes[0] != mediatype.HTML || len(mimes) != len(transfer.TextMimes())+1 {
		t.Fatalf("mimes = %v", mimes)
	}
}

// A secret is offered as text under every text mime and carries the
// password manager hint, so the history refuses it; plain text does
// not.
func TestSecretContentIsTextTheHistoryRefuses(t *testing.T) {
	c := SecretContent("hunter2")
	if !IsSensitive(c.Mimes) {
		t.Errorf("secret mimes %v are not sensitive", c.Mimes)
	}
	for _, m := range []string{mediatype.UTF8Text, mediatype.Text, mediatype.X11UTF8Text} {
		if b, err := c.Bytes(m); err != nil || string(b) != "hunter2" {
			t.Errorf("%s = %q, %v", m, b, err)
		}
	}
	if b, _ := c.Bytes("x-kde-passwordManagerHint"); string(b) != "secret" {
		t.Errorf("hint = %q", b)
	}
	if IsSensitive(transfer.Text("hunter2").Mimes) {
		t.Error("plain text counts as sensitive")
	}
}

// live is how many entries' bytes are allocated, held by anyone.
func live(h *History) int { return h.mem.Stats().Live }

func mustPanic(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s did not panic", what)
		}
	}()
	fn()
}

func TestTheHistoryStaysWithinItsByteBudgetOldestFirst(t *testing.T) {
	h := mustHistory(t, DefaultCapacity, 4, 10)
	for _, s := range []string{"aaaa", "bbbb", "cc"} {
		push(t, h, mediatype.UTF8Text, []byte(s))
	}
	if got := texts(h); !slices.Equal(got, []string{"cc", "bbbb", "aaaa"}) || h.size != 10 {
		t.Fatalf("entries = %v (%d bytes), want all three at exactly the budget", got, h.size)
	}

	push(t, h, mediatype.UTF8Text, []byte("d"))
	if got := texts(h); !slices.Equal(got, []string{"d", "cc", "bbbb"}) || h.size != 7 {
		t.Fatalf("entries = %v (%d bytes), want the oldest gone", got, h.size)
	}

	// A recopy is the newest again, so it outlives older entries.
	push(t, h, mediatype.UTF8Text, []byte("bbbb"))
	push(t, h, mediatype.UTF8Text, []byte("eeee"))
	if got := texts(h); !slices.Equal(got, []string{"eeee", "bbbb", "d"}) || h.size != 9 {
		t.Fatalf("entries = %v (%d bytes), want the least recently copied gone", got, h.size)
	}

	// The largest entry evicts everything else, but never itself.
	h2 := mustHistory(t, DefaultCapacity, 4, 4)
	push(t, h2, mediatype.UTF8Text, []byte("ab"))
	if _, ok := push(t, h2, mediatype.UTF8Text, []byte("wxyz")); !ok {
		t.Fatal("an entry exactly the budget was refused")
	}
	if got := texts(h2); !slices.Equal(got, []string{"wxyz"}) {
		t.Fatalf("entries = %v, want only the largest", got)
	}
}

func TestEveryDroppedEntryIsFreed(t *testing.T) {
	h := mustHistory(t, 3, 4, 8)
	for _, s := range []string{"a", "b", "c"} {
		push(t, h, mediatype.UTF8Text, []byte(s))
	}
	if n := live(h); n != 3 {
		t.Fatalf("%d allocations for 3 entries", n)
	}

	push(t, h, mediatype.UTF8Text, []byte("d"))
	if n := live(h); n != 3 {
		t.Errorf("evicted by count: %d allocations, want 3", n)
	}
	push(t, h, mediatype.UTF8Text, []byte("eeee"))
	push(t, h, mediatype.UTF8Text, []byte("ffff"))
	if n := live(h); n != 2 || h.Len() != 2 {
		t.Errorf("evicted by budget: %d allocations for %d entries, want 2", n, h.Len())
	}
	if err := h.SetBudget(4); err != nil {
		t.Fatal(err)
	}
	if n := live(h); n != 1 || h.Len() != 1 {
		t.Errorf("evicted by a smaller budget: %d allocations for %d entries, want 1", n, h.Len())
	}
	if err := h.SetBudget(8); err != nil {
		t.Fatal(err)
	}
	id, _ := push(t, h, mediatype.UTF8Text, []byte("g"))
	if !h.Remove(id) || live(h) != 1 {
		t.Errorf("removed: %d allocations, want 1", live(h))
	}
	push(t, h, mediatype.UTF8Text, []byte("i"))
	h.ClearUnpinned()
	if n := live(h); n != 0 {
		t.Errorf("cleared: %d allocations, want none", n)
	}
	// A refused or recopied selection allocates nothing.
	push(t, h, mediatype.UTF8Text, []byte("toolong"))
	push(t, h, mediatype.UTF8Text, []byte("h"))
	push(t, h, mediatype.UTF8Text, []byte("h"))
	if n := live(h); n != 1 {
		t.Errorf("%d allocations for one entry", n)
	}
}

func TestAListedEntryOutlivesItsEviction(t *testing.T) {
	h := mustHistory(t, 1, historybudget.MaxEntryBytes, historybudget.MaxEntryBytes)
	push(t, h, URIListMime, []byte("file:///tmp/a.png\n"))
	snap := h.Entries()

	push(t, h, mediatype.UTF8Text, []byte("newer"))
	h.ClearUnpinned()

	if n := live(h); n != 1 {
		t.Fatalf("%d allocations while the snapshot holds the evicted entry, want 1", n)
	}
	e := snap.Entries()[0]
	if got := e.Paths(); !slices.Equal(got, []string{"/tmp/a.png"}) || e.Size() != len("file:///tmp/a.png\n") {
		t.Fatalf("held entry reads %v / %d bytes", got, e.Size())
	}
	snap.Release()
	if n := live(h); n != 0 {
		t.Fatalf("%d allocations after the last holder let go", n)
	}
}

func TestAReleasedSnapshotCannotBeRead(t *testing.T) {
	h := defaultHistory(t)
	push(t, h, mediatype.UTF8Text, []byte("kept"))
	snap := h.Entries()
	e := snap.Entries()[0]
	snap.Release()

	// Still in the history, so the bytes are live: the snapshot alone
	// decides whether its entries may be read.
	mustPanic(t, "reading a released entry", func() { e.Line(10) })
	mustPanic(t, "releasing twice", snap.Release)
	if live(h) != 1 {
		t.Fatal("the history's own entry was freed with the snapshot")
	}
}

func TestBudgetsSmallerThanAnEntryAreRefused(t *testing.T) {
	if _, err := NewHistory(8, 16, 15, 16); err == nil {
		t.Error("a budget below the largest entry was accepted")
	}
	if _, err := NewHistory(8, 16, 16, 16); err != nil {
		t.Errorf("a budget of exactly the largest entry was refused: %v", err)
	}
	h := mustHistory(t, 8, 4, 8)
	push(t, h, mediatype.UTF8Text, []byte("abc"))
	if err := h.SetBudget(3); err == nil {
		t.Error("SetBudget accepted a budget below the largest entry")
	}
	if h.budget != 8 || h.Len() != 1 {
		t.Errorf("a refused budget still applied: budget %d, %d entries", h.budget, h.Len())
	}
}

func TestAZeroBudgetBuildsNoHistory(t *testing.T) {
	if _, err := DefaultHistory(historybudget.Budget{}, historybudget.DefaultPinnedBudget()); err == nil {
		t.Error("a zero budget built a history")
	}
}

func TestCloseFreesEverythingAndRefusesPushes(t *testing.T) {
	h := defaultHistory(t)
	push(t, h, mediatype.UTF8Text, []byte("one"))
	push(t, h, mediatype.PNG, []byte("\x89PNG"))

	h.Close()

	if n := live(h); n != 0 {
		t.Fatalf("%d allocations after Close", n)
	}
	if _, ok, err := h.Push(mediatype.UTF8Text, []byte("late")); err == nil || ok || live(h) != 0 {
		t.Fatalf("a push after Close: %v, %v, %d allocations", ok, err, live(h))
	}
}
